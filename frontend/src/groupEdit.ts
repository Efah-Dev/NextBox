// Editing a group (the nodes page, and the hint when a node's server name
// cannot be looked up): its name and, for a subscription, its address,
// User-Agent and the DNS that looks up its nodes' server names.
import { api, type Group } from './api'
import { t } from './i18n'
import { groupName, httpWarning, promptDialog, run } from './util'

export async function editGroupDialog(g: Group) {
  const fields: Parameters<typeof promptDialog>[1] = [{ label: t('分组名称'), value: groupName(g) }]
  const offered = g.suggestedDns?.resolver
  if (g.url) {
    fields.push(
      { label: t('订阅地址'), value: g.url, warn: httpWarning },
      { label: t('User-Agent（留空用默认）'), value: g.userAgent ?? '' },
      {
        label: t('节点域名 DNS（可选）'),
        value: g.dns?.resolver ?? '',
        placeholder: offered || t('留空用直连 DNS'),
        mono: true,
        hint: offered && !g.dns?.resolver
          ? t('订阅提供了 {0}，填上就会使用。只用来解析这个订阅的节点地址，不影响其他订阅和网站。', offered)
          : t('只用来解析这个订阅的节点地址，不影响其他订阅和网站。留空用直连 DNS。'),
      },
    )
  }
  const r = await promptDialog(g.url ? t('编辑订阅') : t('编辑分组'), fields)
  if (!r) return
  const ok = await run(() => api.editGroup({ ...g, name: r[0], url: r[1] ?? '', userAgent: r[2] ?? '' }), t('已保存'))
  const resolver = (r[3] ?? '').trim()
  if (ok !== undefined && g.url && resolver !== (g.dns?.resolver ?? '')) {
    run(() => api.setGroupDNS(g.id, g.dns?.remote ?? '', resolver))
  }
}
