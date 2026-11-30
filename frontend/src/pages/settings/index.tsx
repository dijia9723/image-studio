import { useCallback, useEffect, useState } from 'react'
import type { FormEvent } from 'react'
import { useSearchParams } from 'react-router-dom'
import { ArrowUpRight, GitBranch } from 'lucide-react'
import { toast } from 'sonner'
import { version } from '../../../package.json'
import ModelsPanel from './ModelsPanel'
import { PageShell } from '@/components/PageShell'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  endpoints,
  type CreditLog,
  type OrderRecord,
} from '@/api'
import { formatTime } from '@/lib/format'
import { appName } from '@/lib/desktopRuntime'
import { ASPECT_RATIOS, RESOLUTIONS, ratioFromSize, resolutionFromSize, sizeFor } from '@/lib/sizes'
import { PREFERENCES_KEY, useStudioStore } from '@/store/useStudioStore'

type Tab = 'usage' | 'models' | 'prefs' | 'about'

const TABS: { key: Tab; label: string }[] = [
  { key: 'usage', label: '账户与用量' },
  { key: 'models', label: '模型管理' },
  { key: 'prefs', label: '生成偏好' },
  { key: 'about', label: '关于' },
]

const REPO_URL = 'https://github.com/dijia9723/image-studio'

function UsagePanel() {
  const balance = useStudioStore((state) => state.balance)
  const refresh = useStudioStore((state) => state.refresh)
  const [logs, setLogs] = useState<CreditLog[]>([])
  const [orders, setOrders] = useState<OrderRecord[]>([])
  const [code, setCode] = useState('')
  const [busy, setBusy] = useState(false)

  const load = useCallback(async () => {
    try {
      const [logList, orderList] = await Promise.all([endpoints.credits.logs(20), endpoints.orders.list()])
      setLogs(logList)
      setOrders(orderList)
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '加载账户数据失败')
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  const redeem = async (event: FormEvent) => {
    event.preventDefault()
    if (!code.trim() || busy) return
    setBusy(true)
    try {
      await endpoints.credits.redeem(code.trim())
      setCode('')
      toast.success('兑换成功，积分已到账')
      await Promise.all([refresh(), load()])
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '兑换失败')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="max-w-3xl space-y-7">
      <Card className="gap-2 p-5 py-5">
        <p className="text-[9px] uppercase tracking-[.16em] text-muted-foreground">当前积分</p>
        <div className="flex items-end justify-between">
          <b className="text-3xl font-semibold tracking-tight">{balance}</b>
          <Button variant="outline" size="sm" onClick={() => void refresh().catch((err: Error) => toast.error(err.message))}>
            刷新余额
          </Button>
        </div>
        <p className="text-[10px] text-muted-foreground">内置模型按生成数量预扣积分，失败或取消排队时退还。自定义模型消耗 0 积分。</p>
      </Card>

      <section>
        <h2 className="text-sm font-medium">兑换积分</h2>
        <form onSubmit={redeem} className="mt-3 flex max-w-md gap-2">
          <Input
            value={code}
            onChange={(event) => setCode(event.target.value)}
            placeholder="输入兑换码"
            className="h-9 text-xs"
          />
          <Button type="submit" size="sm" className="h-9 shrink-0 text-xs" disabled={!code.trim() || busy}>
            兑换
          </Button>
        </form>
      </section>

      <section>
        <div className="mb-2 flex items-center justify-between">
          <h2 className="text-sm font-medium">积分流水</h2>
          <span className="text-[9px] text-muted-foreground">最近 20 条</span>
        </div>
        {logs.length === 0 ? (
          <p className="rounded-lg border border-dashed border-border py-8 text-center text-[10px] text-muted-foreground">
            还没有积分变动
          </p>
        ) : (
          <div className="divide-y divide-border overflow-hidden rounded-lg border border-border">
            {logs.map((log) => (
              <div
                key={log.id}
                className="flex items-center justify-between px-4 py-2.5 text-[10px]"
              >
                <span className="truncate text-muted-foreground">{log.reason}</span>
                <span className="flex shrink-0 items-center gap-4">
                  <i
                    className={`not-italic ${log.change >= 0 ? 'text-emerald-400/80' : 'text-destructive/80'}`}
                  >
                    {log.change >= 0 ? `+${log.change}` : log.change}
                  </i>
                  <span className="w-16 text-right text-muted-foreground/70">余额 {log.balance}</span>
                  <span className="w-16 text-right text-muted-foreground/70">{formatTime(log.created_at)}</span>
                </span>
              </div>
            ))}
          </div>
        )}
      </section>

      <section>
        <h2 className="mb-2 text-sm font-medium">历史订单</h2>
        {orders.length === 0 ? (
          <p className="rounded-lg border border-dashed border-border py-8 text-center text-[10px] text-muted-foreground">
            还没有订单
          </p>
        ) : (
          <div className="divide-y divide-border overflow-hidden rounded-lg border border-border">
            {orders.map((order) => (
              <div
                key={order.id}
                className="flex items-center justify-between px-4 py-2.5 text-[10px]"
              >
                <span className="truncate text-muted-foreground">
                  #{order.id} {order.product}
                </span>
                <span className="flex shrink-0 items-center gap-4">
                  <span className="text-muted-foreground/70">¥{order.amount}</span>
                  <Badge variant={order.status === 'paid' ? 'success' : 'warning'} className="text-[10px]">
                    {order.status === 'paid' ? '已支付' : '待支付'}
                  </Badge>
                  <span className="w-16 text-right text-muted-foreground/70">{formatTime(order.created_at)}</span>
                </span>
              </div>
            ))}
          </div>
        )}
      </section>
    </div>
  )
}

function PrefsPanel() {
  const size = useStudioStore((state) => state.size)
  const quality = useStudioStore((state) => state.quality)
  const format = useStudioStore((state) => state.format)
  const update = useStudioStore((state) => state.update)
  const ratio = ratioFromSize(size)
  const resolution = resolutionFromSize(size)

  const apply = (patch: Partial<{ size: string; quality: string; format: string }>) => {
    update(patch)
    window.localStorage.setItem(
      PREFERENCES_KEY,
      JSON.stringify({ size, quality, format, ...patch }),
    )
    toast.success('偏好已保存', { id: 'preferences-saved' })
  }

  return (
    <div className="max-w-2xl">
      <h2 className="text-sm font-medium">生成偏好</h2>
      <p className="mt-1 text-[11px] text-muted-foreground">设置生成工作台的默认输出参数，立即生效</p>
      <div className="mt-6 space-y-5">
        <div>
          <p className="mb-2 text-[10px] text-muted-foreground">默认画面比例</p>
          <div className="grid grid-cols-5 gap-2">
            {ASPECT_RATIOS.map((option) => (
              <Button key={option} variant={ratio === option ? 'default' : 'outline'} size="sm" className="text-[11px]" onClick={() => apply({ size: sizeFor(option, resolution) })}>
                {option}
              </Button>
            ))}
          </div>
        </div>
        <div>
          <p className="mb-2 text-[10px] text-muted-foreground">默认清晰度</p>
          <div className="grid grid-cols-3 gap-2">
            {RESOLUTIONS.map((option) => (
              <Button key={option} variant={resolution === option ? 'default' : 'outline'} size="sm" className="text-[11px]" onClick={() => apply({ size: sizeFor(ratio, option) })}>
                {option}
              </Button>
            ))}
          </div>
        </div>
        <div>
          <p className="mb-2 text-[10px] text-muted-foreground">默认质量</p>
          <div className="grid grid-cols-4 gap-2">
            {['自动', '低', '中', '高'].map((option) => (
              <Button key={option} variant={quality === option ? 'default' : 'outline'} size="sm" className="text-[11px]" onClick={() => apply({ quality: option })}>
                {option}
              </Button>
            ))}
          </div>
        </div>
        <div>
          <p className="mb-2 text-[10px] text-muted-foreground">默认格式</p>
          <div className="grid grid-cols-4 gap-2">
            {['PNG', 'JPEG', 'WebP', 'Base64'].map((option) => (
              <Button key={option} variant={format === option ? 'default' : 'outline'} size="sm" className="text-[11px]" onClick={() => apply({ format: option })}>
                {option}
              </Button>
            ))}
          </div>
        </div>
      </div>
    </div>
  )
}

function AboutPanel() {
  return (
    <div className="max-w-2xl space-y-5">
      <Card className="gap-3 p-5 py-5">
        <div className="flex items-center gap-3">
          <img src="/image-studio-logo.png" alt="" className="size-11 rounded-lg" />
          <div>
            <h2 className="text-sm font-medium">{appName}</h2>
            <p className="text-[10px] text-muted-foreground">版本 {version}</p>
          </div>
        </div>
        <p className="text-[11px] leading-relaxed text-muted-foreground">
          基于生图大模型的图片编辑工作台。支持导入模型服务商与模型参数，在工作台完成生图、编辑、批量处理，并对生成的图片进行下载与导出。
        </p>
      </Card>

      <section className="rounded-lg border border-border p-5">
        <h3 className="text-sm font-medium">开源仓库</h3>
        <p className="mt-1 text-[11px] text-muted-foreground">问题反馈、功能建议与更新日志见 GitHub 仓库。</p>
        <a
          href={REPO_URL}
          target="_blank"
          rel="noreferrer"
          className="mt-3 inline-flex items-center gap-1.5 text-[11px] text-[#a79eff] hover:text-[#b7afff]"
        >
          <GitBranch className="size-3.5" aria-hidden="true" />
          github.com/dijia9723/image-studio
          <ArrowUpRight className="size-3" aria-hidden="true" />
        </a>
      </section>
    </div>
  )
}

export default function SettingsPage() {
  const [params, setParams] = useSearchParams()
  const tab = TABS.find((item) => item.key === params.get('tab'))?.key ?? 'usage'

  return (
    <PageShell label="Preferences" title="设置" description="管理账户积分、模型、生成偏好和项目信息">
      <Tabs value={tab} onValueChange={(value) => setParams({ tab: value })} orientation="vertical" className="grid gap-6 lg:grid-cols-[190px_1fr]">
        <TabsList className="h-fit w-full flex-col items-stretch rounded-none border-r border-border bg-transparent p-0 pr-4 lg:w-[190px]">
          {TABS.map((item) => (
            <TabsTrigger
              key={item.key}
              value={item.key}
              className="flex-none justify-start rounded-md px-3 py-2.5 text-[11px] data-[state=active]:bg-white/[0.06] data-[state=active]:text-foreground data-[state=active]:shadow-none"
            >
              {item.label}
            </TabsTrigger>
          ))}
        </TabsList>
        <div>
          {tab === 'usage' && <UsagePanel />}
          {tab === 'models' && <ModelsPanel />}
          {tab === 'prefs' && <PrefsPanel />}
          {tab === 'about' && <AboutPanel />}
        </div>
      </Tabs>
    </PageShell>
  )
}
