'use client'
import { useEffect, useState, FormEvent } from 'react'
import api, { getProviders } from '@/lib/api'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'

export function StatementAdjustment() {
  const [providers, setProviders] = useState<{ id: number; name: string }[]>([])
  const [message, setMessage] = useState('')
  useEffect(() => {
    getProviders()
      .then((r) => setProviders(r.data || []))
      .catch(() => setMessage('读取供应商失败'))
  }, [])
  async function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const fields = new FormData(e.currentTarget)
    try {
      await api.put('/accounting/statement-adjustment', {
        provider_id: Number(fields.get('provider')),
        date: fields.get('date'),
        net_credit: Number(fields.get('credit')),
        price: Number(fields.get('price')),
      })
      setMessage('已保存。可在 qh-api 经营账单中重算这一天。')
    } catch {
      setMessage('保存失败，请检查输入后重试。')
    }
  }
  return (
    <form onSubmit={save} className="max-w-md space-y-4">
      <label className="block">
        供应商
        <select
          name="provider"
          required
          className="block w-full border rounded p-2"
        >
          <option value="">请选择</option>
          {providers.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </select>
      </label>
      <label className="block">
        账单日期
        <Input required type="date" name="date" />
      </label>
      <label className="block">
        当天净到账及调整额度（供应商单位）
        <Input required type="number" step="any" name="credit" />
      </label>
      <p className="text-sm text-muted-foreground">
        计入充值到账、赠送及其他非消费变动，扣回填负数。确认当天没有变动时填
        0。实际付款在记账记录中登记。
      </p>
      <label className="block">
        当日采购单价（人民币元 / 供应商单位）
        <Input
          required
          type="number"
          min="0.00000001"
          step="any"
          name="price"
        />
      </label>
      <Button type="submit">保存当日核对值</Button>
      <p role="status">{message}</p>
    </form>
  )
}
