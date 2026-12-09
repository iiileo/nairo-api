import { Radio, RefreshCw, Trash2 } from 'lucide-react'
import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import { api, type AccountItem, type DeviceNotifyItem } from '@/lib/api'
import { shortTime } from '@/lib/format'
import { labels } from '@/lib/labels'
import { cn } from '@/lib/utils'

function channelLabel(ch: string) {
  switch (ch) {
    case 'wechat':
      return '微信'
    case 'alipay':
      return '支付宝'
    default:
      return ch || '其他'
  }
}

function matchStatusLabel(item: DeviceNotifyItem) {
  if (item.matched) return '已匹配'
  switch (item.match_status) {
    case 'ignored':
      return '已忽略'
    case 'no_match':
      return '未匹配'
    case 'no_amount':
      return '无金额'
    case 'zero_amount':
      return '金额为0'
    case 'bad_amount':
      return '金额无效'
    default:
      return '未匹配'
  }
}

export function DeviceNotifyDrawer({
  account,
  onClose,
}: {
  account: AccountItem | null
  onClose: () => void
}) {
  const [items, setItems] = useState<DeviceNotifyItem[]>([])
  const [loading, setLoading] = useState(false)
  const [clearing, setClearing] = useState(false)
  const [onlyMatched, setOnlyMatched] = useState(false)

  const accountId = account?.id ?? ''

  const load = useCallback(
    async (silent = false) => {
      if (!accountId) return
      if (!silent) setLoading(true)
      try {
        const res = await api.deviceNotifies(accountId, {
          only_matched: onlyMatched,
          limit: 100,
        })
        setItems(res.items ?? [])
      } catch {
        if (!silent) toast.error('加载设备通知失败')
      } finally {
        if (!silent) setLoading(false)
      }
    },
    [accountId, onlyMatched],
  )

  useEffect(() => {
    if (!accountId) {
      setItems([])
      return
    }
    void load(false)
    const timer = window.setInterval(() => {
      void load(true)
    }, 5_000)
    return () => window.clearInterval(timer)
  }, [accountId, load])

  async function handleClear() {
    if (!accountId || clearing) return
    setClearing(true)
    try {
      await api.clearDeviceNotifies(accountId)
      setItems([])
      toast.success('已清空该设备通知记录')
    } catch {
      toast.error('清空失败')
    } finally {
      setClearing(false)
    }
  }

  const deviceTitle = account
    ? account.name || account.channel_label || labels.channel(account.channel)
    : ''

  return (
    <Sheet open={!!account} onOpenChange={(open) => !open && onClose()}>
      <SheetContent
        side="right"
        className="flex w-full flex-col gap-0 p-0 sm:max-w-lg md:max-w-xl"
      >
        <SheetHeader className="border-b border-border px-5 py-4 pr-12 text-left">
          <SheetTitle className="flex items-center gap-2 text-base">
            <Radio className="size-4 shrink-0 text-primary" />
            <span className="truncate">设备通知 · {deviceTitle}</span>
          </SheetTitle>
          <SheetDescription>
            展示该监控设备上报并入库的通知记录（每 5 秒自动刷新）。
          </SheetDescription>
          <div className="flex flex-wrap items-center gap-2 pt-2">
            {account ? (
              <Badge variant={account.online ? 'default' : 'secondary'}>
                {account.online ? 'App 在线' : 'App 离线'}
              </Badge>
            ) : null}
            <Button
              type="button"
              variant={onlyMatched ? 'default' : 'outline'}
              size="sm"
              className="h-7 px-2.5 text-xs"
              onClick={() => setOnlyMatched((v) => !v)}
            >
              {onlyMatched ? '仅已匹配' : '全部'}
            </Button>
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="h-7 px-2.5 text-xs"
              onClick={() => void load(false)}
              disabled={loading}
            >
              <RefreshCw className={cn('size-3.5', loading && 'animate-spin')} />
              刷新
            </Button>
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="h-7 px-2.5 text-xs"
              onClick={() => void handleClear()}
              disabled={clearing || items.length === 0}
            >
              <Trash2 className="size-3.5" />
              清空
            </Button>
          </div>
        </SheetHeader>

        <div className="flex-1 overflow-y-auto px-5 py-4">
          {loading && items.length === 0 ? (
            <div className="rounded-xl border border-dashed px-4 py-16 text-center text-sm text-muted-foreground">
              加载中…
            </div>
          ) : items.length === 0 ? (
            <div className="rounded-xl border border-dashed px-4 py-16 text-center text-sm text-muted-foreground">
              暂无该设备的通知记录
            </div>
          ) : (
            <ul className="space-y-2.5">
              {items.map((item) => (
                <li
                  key={item.id}
                  className="rounded-xl border bg-card px-4 py-3 shadow-sm"
                >
                  <div className="flex flex-wrap items-start justify-between gap-2">
                    <div className="min-w-0 flex-1 space-y-1.5">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <Badge variant="secondary">{channelLabel(item.channel)}</Badge>
                        {item.matched ? (
                          <Badge className="bg-emerald-600 hover:bg-emerald-600">已匹配</Badge>
                        ) : (
                          <Badge variant="outline">{matchStatusLabel(item)}</Badge>
                        )}
                        {item.amount_hint ? (
                          <Badge
                            variant="outline"
                            className="border-primary/40 bg-primary/10 font-mono text-primary"
                          >
                            金额 ¥{item.amount_hint}
                          </Badge>
                        ) : null}
                        {item.match_keyword ? (
                          <Badge
                            variant="outline"
                            className="border-sky-500/40 bg-sky-500/10 text-sky-700"
                          >
                            关键字：{item.match_keyword}
                          </Badge>
                        ) : null}
                        {item.source ? (
                          <Badge variant="outline" className="text-[10px] uppercase text-muted-foreground">
                            {item.source}
                          </Badge>
                        ) : null}
                      </div>
                      <div className="break-words text-sm font-semibold leading-snug">
                        {item.title || '（无标题）'}
                      </div>
                      <div className="whitespace-pre-wrap break-words text-sm text-muted-foreground">
                        {item.body || '（无内容）'}
                      </div>
                      {item.match_reason ? (
                        <div className="text-xs text-muted-foreground/90">{item.match_reason}</div>
                      ) : null}
                    </div>
                    <div className="shrink-0 text-right text-xs text-muted-foreground">
                      <div>{item.app_label || item.package_name}</div>
                      <div>{shortTime(item.posted_at || item.created_at)}</div>
                    </div>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </div>
      </SheetContent>
    </Sheet>
  )
}
