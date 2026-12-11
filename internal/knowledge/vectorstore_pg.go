package knowledge

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// ErrVectorExtensionMissing 表示数据库未安装 pgvector 扩展。
var ErrVectorExtensionMissing = errors.New("数据库未安装 pgvector 扩展")

// PgVectorStore 是基于 pgvector 的向量索引实现。
// 向量存在 knowledge_embeddings 表，维度记录在 knowledge_embeddings_meta；维度变化时整表重建。
type PgVectorStore struct {
	// DB 是 PostgreSQL 连接；调用方必须使用项目内的 pgx 兼容驱动。
	DB *sql.DB
	// dim 是当前索引维度；0 表示尚未初始化。
	dim int
}

// NewPgVectorStore 构造 pgvector 索引。
func NewPgVectorStore(db *sql.DB) *PgVectorStore {
	return &PgVectorStore{DB: db}
}

// EnsureIndex 确保扩展、元表与向量表按给定维度就绪。
func (s *PgVectorStore) EnsureIndex(dim int) error {
	if dim <= 0 {
		return ErrInvalidDimension
	}
	if s == nil || s.DB == nil {
		return ErrVectorExtensionMissing
	}
	// 扩展缺失时给出明确错误，避免后续 SQL 报晦涩的类型不存在。
	// exists 是扩展存在标记。
	var exists int
	// err 是扩展存在性查询失败原因。
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM pg_extension WHERE extname = 'vector'`).Scan(&exists); err != nil {
		return err
	}
	if exists == 0 {
		return ErrVectorExtensionMissing
	}
	// 元表随索引首次使用创建，避免把建表塞进启动迁移、导致未升级镜像时应用无法启动。
	if _, err := s.DB.Exec(`CREATE TABLE IF NOT EXISTS knowledge_embeddings_meta (
    id INTEGER PRIMARY KEY,
    dimension INTEGER NOT NULL DEFAULT 0
)`); err != nil {
		return err
	}
	// current 是已记录的维度。
	var current int
	// err 是维度读取失败原因；无行属首次初始化。
	if err := s.DB.QueryRow(`SELECT dimension FROM knowledge_embeddings_meta WHERE id = 1`).Scan(&current); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if current == dim && s.dim == dim {
		return nil
	}
	// 维度变化或首次初始化：重建向量表，避免旧维度数据污染检索。
	// err 是删除旧向量表失败原因。
	if _, err := s.DB.Exec(fmt.Sprintf(`DROP TABLE IF EXISTS knowledge_embeddings`)); err != nil {
		return err
	}
	// createSQL 是带固定维度的向量表。
	createSQL := fmt.Sprintf(`CREATE TABLE knowledge_embeddings (
    id BIGINT PRIMARY KEY,
    embedding vector(%d) NOT NULL
)`, dim)
	// err 是建表失败原因。
	if _, err := s.DB.Exec(createSQL); err != nil {
		return err
	}
	// err 是写入维度元数据失败原因。
	if _, err := s.DB.Exec(`INSERT INTO knowledge_embeddings_meta (id, dimension) VALUES (1, ?)
ON CONFLICT (id) DO UPDATE SET dimension = EXCLUDED.dimension`, dim); err != nil {
		return err
	}
	s.dim = dim
	return nil
}

// Put 写入或覆盖一条向量。
func (s *PgVectorStore) Put(id int64, embedding []float32) error {
	if len(embedding) == 0 {
		return ErrInvalidDimension
	}
	// literal 是 pgvector 的文本字面量。
	literal := vectorLiteral(embedding)
	// err 是写入向量失败原因。
	_, err := s.DB.Exec(`INSERT INTO knowledge_embeddings (id, embedding) VALUES (?, ?::vector)
ON CONFLICT (id) DO UPDATE SET embedding = EXCLUDED.embedding`, id, literal)
	return err
}

// Delete 删除一条向量。
func (s *PgVectorStore) Delete(id int64) error {
	// err 是删除向量失败原因。
	_, err := s.DB.Exec(`DELETE FROM knowledge_embeddings WHERE id = ?`, id)
	return err
}

// Knn 返回与查询向量最接近的 k 条结果，按余弦距离升序。
func (s *PgVectorStore) Knn(embedding []float32, k int) ([]ScoredID, error) {
	if k <= 0 {
		return nil, nil
	}
	// literal 是查询向量字面量。
	literal := vectorLiteral(embedding)
	// rows、err 是查询结果。
	rows, err := s.DB.Query(`SELECT id, 1 - (embedding <=> ?::vector) AS score
FROM knowledge_embeddings ORDER BY embedding <=> ?::vector LIMIT ?`, literal, literal, k)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// results 是累积结果。
	results := make([]ScoredID, 0, k)
	for rows.Next() {
		// item 是当前结果。
		var item ScoredID
		// scanErr 是当前行扫描失败原因。
		if scanErr := rows.Scan(&item.ID, &item.Score); scanErr != nil {
			return nil, scanErr
		}
		results = append(results, item)
	}
	return results, rows.Err()
}

// Clear 清空索引。
func (s *PgVectorStore) Clear() error {
	// err 是清空失败原因。
	_, err := s.DB.Exec(`DELETE FROM knowledge_embeddings`)
	return err
}

// vectorLiteral 把向量转成 pgvector 接受的 '[a,b,c]' 字面量。
func vectorLiteral(vector []float32) string {
	// parts 是各分量的十进制文本。
	parts := make([]string, 0, len(vector))
	// value 是当前分量。
	for _, value := range vector {
		parts = append(parts, strconv.FormatFloat(float64(value), 'f', -1, 32))
	}
	return "[" + strings.Join(parts, ",") + "]"
}

// 编译期断言：PgVectorStore 必须实现 VectorStore。
var _ VectorStore = (*PgVectorStore)(nil)
