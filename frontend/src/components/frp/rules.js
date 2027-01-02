import { api } from '@/lib/api'

export function endpoint(host, port) {
  if (!host) return String(port)
  return host.includes(':') && !host.startsWith('[') ? `[${host}]:${port}` : `${host}:${port}`
}

export function canBind(type) {
  return type === 'tcp' || type === 'udp'
}

export function pendingBinding(rule) {
  return !rule.binding && !rule.paused && !!rule.candidate && canBind(rule.type)
}

export function sameBinding(a, b) {
  return a?.instanceId === b?.instanceId && a?.container === b?.container &&
    a?.device === b?.device && a?.address === b?.address
}

export function sameRule(a, b) {
  const fields = ['name', 'type', 'localIP', 'localPort', 'remotePort', 'comment']
  return fields.every(key => a[key] === b[key]) &&
    !!a.paused === !!b.paused && sameBinding(a.binding, b.binding)
}

export async function readRules(signal) {
  const { config, proxies } = await api('/proxies', { signal })
  if (!Array.isArray(proxies) || !config ||
      proxies.some(rule => !rule?.name || typeof rule.type !== 'string' ||
        !Number.isInteger(rule.remotePort) || !Number.isInteger(rule.localPort)) ||
      new Set(proxies.map(rule => rule.name)).size !== proxies.length) {
    throw new Error('无法核对 FRP 配置，请重新加载')
  }
  return { serverAddr: config.serverAddr, serverPort: config.serverPort, proxies }
}

export async function recheckRules(snapshot, signal) {
  const current = await readRules(signal)
  if (current.serverAddr !== snapshot.serverAddr || current.serverPort !== snapshot.serverPort) {
    throw new Error('FRP 服务器已变化，请关闭并重载配置后再操作')
  }
  return current.proxies
}

// Sorting and background reconciliation can both change the position of a rule.
export function originalIndex(rules, original) {
  const index = rules.findIndex(rule => rule.name === original.name)
  const current = rules[index]
  if (!current || !sameRule(current, original)) {
    throw new Error('原规则已变化，请关闭并重载配置后再操作')
  }
  return index
}

export function conflict(rules, proxy, original) {
  for (const rule of rules) {
    if (rule.name === original?.name) continue
    if (rule.name === proxy.name) return '规则名称已被使用'
    if (rule.type.toLowerCase() === proxy.type && rule.remotePort === proxy.remotePort) {
      return `${proxy.type.toUpperCase()} 远程端口 ${proxy.remotePort} 已由「${rule.name}」使用${rule.paused ? '（已暂停）' : ''}`
    }
  }
  return ''
}

export async function readTargets(signal) {
  const { targets } = await api('/proxies/container-targets', { signal, timeoutMs: 15000 })
  if (!Array.isArray(targets)) throw new Error('无法读取容器网卡')
  const addresses = new Map()
  for (const target of targets) {
    addresses.set(target.address, (addresses.get(target.address) || 0) + 1)
  }
  return targets.map(({ instanceId, container, device, address }) => ({
    binding: { instanceId, container, device, address },
    disabled: addresses.get(address) !== 1 || !instanceId || !container || !device || !address,
  }))
}
