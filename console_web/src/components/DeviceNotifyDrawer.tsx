import { Radio, Trash2 } from 'lucide-react'
import { useEffect, useMemo, useState } from 'react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from '@/components/ui/sheet'
import {
  connectDeviceNotify,
  type DeviceNotifyConnState,
  type DeviceNotifyMessage,
} from '@/lib/deviceNotifyWs'
import { shortTime } from '@/lib/format'
import { cn } from '@/lib/utils'

const MAX_ITEMS = 200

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

function stateLabel(s: DeviceNotifyConnState) {
  switch (s) {
    case 'open':
      return '已连接'
    case 'connecting':
      return '连接中'
    case 'closed':
      return '已断开，重连中'
    case 'error':
      return '连接异常'
    default:
      return '未连接'
  }
}

export function DeviceNotifyDrawer({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const [items, setItems] = useState<DeviceNotifyMessage[]>([])
  const [state, setState] = useState<DeviceNotifyConnState>('idle')
  const [onlyMatched, setOnlyMatched] = useState(false)

  useEffect(() => {
    if (!open) return
    return connectDeviceNotify({
      onState: setState,
      onMessage: (msg) => {
        setItems((prev) => {
          if (msg.raw_key && prev.some((x) => x.raw_key === msg.raw_key)) return prev
          return [msg, ...prev].slice(0, MAX_ITEMS)
        })
      },
    })
  }, [open])

  const visible = useMemo(
    () => (onlyMatched ? items.filter((x) => x.matched) : items),
    [items, onlyMatched],
  )

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        side="right"
        className="flex w-full flex-col gap-0 p-0 sm:max-w-lg md:max-w-xl"
      >
        <SheetHeader className="border-b border-border px-5 py-4 pr-12 text-left">
          <SheetTitle className="flex items-center gap-2 text-base">
            <Radio className="size-4 text-primary" />
            设备通知
          </SheetTitle>
          <SheetDescription>
            App 监听微信 / 支付宝通知后经 WebSocket 直推；空标题空正文已过滤。
          </SheetDescription>
          <div className="flex flex-wrap items-center gap-2 pt-2">
            <Badge
              variant="outline"
              className={cn(
                state === 'open' && 'border-emerald-500/40 bg-emerald-500/10 text-emerald-700',
                (state === 'connecting' || state === 'closed') &&
                  'border-amber-500/40 bg-amber-500/10 text-amber-700',
                state === 'error' && 'border-destructive/40 bg-destructive/10 text-destructive',
              )}
            >
              {stateLabel(state)}
            </Badge>
            <Button
              type="button"
              variant={onlyMatched ? 'default' : 'outline'}
              size="sm"
              className="h-7 px-2.5 text-xs"
              onClick={() => setOnlyMatched((v) => !v)}
            >
              {onlyMatched ? '仅收款' : '全部'}
            </Button>
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="h-7 px-2.5 text-xs"
              onClick={() => setItems([])}
              disabled={items.length === 0}
            >
              <Trash2 className="size-3.5" />
              清空
            </Button>
          </div>
        </SheetHeader>

        <div className="flex-1 overflow-y-auto px-5 py-4">
          {visible.length === 0 ? (
            <div className="rounded-xl border border-dashed px-4 py-16 text-center text-sm text-muted-foreground">
              {state === 'open'
                ? '已连接，等待手机推送通知…'
                : '正在连接实时通道，请确认已扫码绑定设备且 App 在线'}
            </div>
          ) : (
            <ul className="space-y-2.5">
              {visible.map((item) => (
                <li
                  key={item.raw_key || `${item.received_at}-${item.title}`}
                  className="rounded-xl border bg-card px-4 py-3 shadow-sm"
                >
                  <div className="flex flex-wrap items-start justify-between gap-2">
                    <div className="min-w-0 flex-1 space-y-1">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <Badge variant="secondary">{channelLabel(item.channel)}</Badge>
                        {item.matched ? (
                          <Badge className="bg-emerald-600 hover:bg-emerald-600">已匹配</Badge>
                        ) : (
                          <Badge variant="outline">未匹配</Badge>
                        )}
                        {item.amount_hint ? (
                          <span className="text-sm font-semibold text-primary">
                            ¥{item.amount_hint}
                          </span>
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
                      <div>{item.account_name || item.callback_id}</div>
                      <div>{item.app_label || item.package_name}</div>
                      <div>{shortTime(item.posted_at || item.received_at)}</div>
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
