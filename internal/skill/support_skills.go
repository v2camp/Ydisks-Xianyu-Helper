// support_skills.go 定义客服端内置动线：议价与售后。
//
// 两条动线共用订单与商品只读能力，区别在目标：议价围绕价格下限给出报价，
// 售后围绕订单状态判断能否履约。流程正文写业务步骤，不写代码、不含个案信息。
package skill

import "xianyu-go/internal/capability"

// SupportSkills 返回客服端内置动线。
func SupportSkills() []Skill {
	return []Skill{
		{
			Name:        "support.bargain",
			Description: "议价与报价：买家问能否便宜、要优惠、砍价时使用",
			Procedure:   "1. 先调用 quote_price 查当前商品允许的最低成交价；2. 报价不得低于该下限，低于下限不得承诺；3. 报出价格时明确说清金额与单位；4. 买家追问更低价格时，说明已是最低价，不再让步；5. 若当前会话已超过砍价轮次，只能礼貌说明不再优惠。",
			Capabilities: []string{
				capability.CapQuote, capability.CapAdjustPrice, capability.CapItemGet,
			},
			ConfirmPolicy: ConfirmNone,
		},
		{
			Name:        "support.aftersales",
			Description: "售后与履约：买家问发货进度、没收到、链接失效、能否退换时使用",
			Procedure:   "1. 先调用 order_list 或 order_get 查当前会话的订单事实；2. 有订单事实时按事实回答，不得推测未付款或未下单；3. 需要确认商品信息时调用 item_get；4. 涉及退款、赔付、发票、退换政策时，没有确定事实就转人工核实，不得编造；5. 不得承诺具体补偿金额或发货时间。",
			Capabilities: []string{
				capability.CapOrderList, capability.CapOrderGet, capability.CapItemGet,
			},
			ConfirmPolicy: ConfirmNone,
		},
	}
}
