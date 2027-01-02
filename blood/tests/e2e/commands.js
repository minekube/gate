// node commands.js GATE BASEPORT [real] VERSIONS... : command trees, tab completion, /glist, /send and permissions.
// Without `real` the servers are scripted. Two proxies share them: the first with defaults, the second
// with announceProxyCommands off and permissions on. Uses 10 ports per version.
const mc = require('minecraft-protocol'); const fs = require('fs'); const { spawn } = require('child_process')
let [gate, base, ...versions] = process.argv.slice(2); base = +base
const real = versions[0] === 'real'; if (real) versions.shift()
if (!versions.length) versions = real ? ['1.12.2', '1.16.5'] : ['1.7', '1.8.8', '1.12.2', '1.13.2', '1.16.5', '1.18.2', '1.19.4', '1.20.4', '1.21.4', '1.21.11', '1.21.5', '26.1']
const kids = []; const stop = c => { for (const k of kids) try { process.kill(-k.pid, 'SIGKILL') } catch {}; process.exit(c) }
const start = (cmd, args, sink) => { const k = spawn(cmd, args, { detached: true }); k.stderr?.on('data', d => sink(d)); k.stdout?.on('data', d => sink(d)); kids.push(k); return k }
const sleep = ms => new Promise(r => setTimeout(r, ms))
process.on('SIGTERM', () => stop(1))

async function run (version, p) {
  const log = []; let out = ''; const need = (what, ok, extra = '') => { if (!ok) throw new Error(`${what} ${extra}`); log.push(what) }
  const until = async (what, f, ms = 15000) => { const t = Date.now(); while (!f()) { if (Date.now() - t > ms) throw new Error('timeout: ' + what); await sleep(20) } log.push(what) }
  const botv = version.startsWith('26.1') ? '26.1' : version; const data = require('minecraft-data')(botv); const v = data.version.version
  try {
    const dir = `${__dirname}/run/commands-${version}`; fs.mkdirSync(dir, { recursive: true })
    const conf = (port, more) => `config:\n  bind: 127.0.0.1:${port}\n  onlineMode: false\n  forceKeyAuthentication: false\n  quota: {connections: {enabled: false}, logins: {enabled: false}}\n  servers: {a: 127.0.0.1:${p + 1}, b: 127.0.0.1:${p + 2}}\n  try: [a]\n${more}`
    fs.writeFileSync(`${dir}/1.yml`, conf(p, ''))
    fs.writeFileSync(`${dir}/2.yml`, conf(p + 3, `  announceProxyCommands: false\n  requireBuiltinCommandPermissions: true\n  builtinCommandRefusedMessage: 'no {node}'\n  permissions: {default: [gate.command.server], players: {Boss: ['*']}, deny: {Boss: [gate.command.send]}}\n`))
    const seen = []
    if (real) {
      // Operators get the whole tree, with every argument type.
      const ops = ['Tester', 'Plain'].map(name => { const h = require('crypto').createHash('md5').update('OfflinePlayer:' + name).digest(); h[6] = h[6] & 15 | 48; h[8] = h[8] & 63 | 128; return { uuid: h.toString('hex').replace(/^(.{8})(.{4})(.{4})(.{4})/, '$1-$2-$3-$4-'), name, level: 4, bypassesPlayerLimit: false } })
      for (const i of [1, 2]) { const d = `${__dirname}/../paper/run/${version}-legacy-${i}`; fs.mkdirSync(d, { recursive: true }); fs.writeFileSync(`${d}/ops.json`, JSON.stringify(ops)) }
      start(`${__dirname}/paper.sh`, [version, p, 'legacy'], d => { out += d })
    } else for (const i of [1, 2]) scripted(botv, data, p + i, seen)
    for (const i of [1, 2]) for (let n = 0; ; n++) { try { await mc.ping({ host: '127.0.0.1', port: p + i, version: botv, closeTimeout: 1000 }); break } catch { if (n > 300) throw new Error('server not up'); await sleep(300) } }
    for (const i of [1, 2]) start(gate, [`${dir}/${i}.yml`], d => { out += d })
    await until('gates up', () => (out.match(/listening on/g) || []).length === 2)

    const join = async (name, port) => {
      const c = mc.createClient({ host: '127.0.0.1', port, version: botv, username: name, auth: 'offline', hideErrors: false })
      const b = { c, lines: [], logins: 0, tree: null, tabs: [], error: null }
      c.on('login', () => b.logins++); c.on('error', e => { b.error = e }); c.on('end', r => { b.ended = r }); c.on('declare_commands', t => { b.tree = t; b.trees = (b.trees || 0) + 1 })
      c.on('tab_complete', t => b.tabs.push(t)); c.on('kick_disconnect', k => { b.error = new Error('kick ' + JSON.stringify(k)) })
      for (const n of ['chat', 'system_chat']) c.on(n, m => b.lines.push(JSON.stringify(m.message ?? m.content)))
      // Keeps real servers from waiting for the world to load.
      c.on('position', q => { if (q.teleportId !== undefined) c.write('teleport_confirm', { teleportId: q.teleportId }) })
      b.tab = async (text, ms) => {
        b.tabs = []; const id = 1 + Math.floor(Math.random() * 1000)
        c.write('tab_complete', v >= 393 ? { transactionId: id, text } : { text, assumeCommand: false, lookedAtBlock: undefined, block: undefined })
        await until('tab ' + text, () => b.tabs.length > 0, ms)
        const t = b.tabs[0]; if (v >= 393) need('transaction', t.transactionId === id)
        return { start: t.start, length: t.length, words: t.matches.map(m => typeof m === 'string' ? m : m.match) }
      }
      b.says = async (cmd, re) => { b.lines = []; c.chat(cmd); await until(cmd, () => b.lines.some(l => re.test(l))) }
      await until(name + ' joined', () => b.error || b.logins === 1); if (b.error) throw b.error
      return b
    }
    const one = await join('Tester', p), two = await join('Other', p), plain = await join('Plain', p + 3), boss = await join('Boss', p + 3)
    const all = [one, two, plain, boss]

    if (v >= 393) {
      await until('trees', () => all.every(b => b.tree)); await sleep(real ? 1000 : 200)
      const mine = paths(one.tree), theirs = paths(plain.tree)
      const own = x => /^\/(server|glist|send)(\/|\|)/.test(x)
      const lost = [...theirs].filter(x => !mine.has(x) && !own(x)), extra = [...mine].filter(x => !theirs.has(x) && !own(x))
      need('server nodes intact', !lost.length && !extra.length, JSON.stringify([lost.slice(0, 5), extra.slice(0, 5)]))
      need('server nodes', theirs.size >= (real ? 500 : 4), theirs.size)
      const got = [...mine].filter(own).map(x => x.split('|')[0]).sort()
      need('proxy nodes', got.join() === '/glist,/glist/server,/send,/send/player,/send/player/server,/server,/server/server', got)
      log.push(`${one.tree.nodes.length} nodes`)
    }
    let t = await one.tab('/server '); need('servers', t.words.join() === 'a,b', t.words); if (v >= 393) need('range', t.start === 8 && t.length === 0)
    t = await one.tab('/send tes'); need('players', t.words.join() === 'Tester', t.words); if (v >= 393) need('range', t.start === 6 && t.length === 3)
    t = await one.tab('/send Tester B'); need('second argument', t.words.join() === 'b', t.words)
    if (v < 393) { t = await one.tab('/'); need('merged names', ['/server', '/glist', '/send'].every(w => t.words.includes(w)) && t.words.length > 3 && t.words.join() === [...t.words].sort().join(), t.words); t = await one.tab('/gl'); need('merged glist', t.words.includes('/glist') && !t.words.includes('/server'), t.words) }
    await one.says('/server', /servers \(2\)/i); await one.says('/glist', /\/glist all/); await one.says('/glist all', /\[a\].*(Tester|Other).*online/); await one.says('/glist b', /\[b\]/); await one.says('/glist zz', /doesn't exist/)
    await one.says('/send nobody b', /nobody/); await one.says('/send Other', /Usage/)
    one.c.chat('/send Other b'); await until('Other moved', () => two.logins === 2); need('Tester stayed', one.logins === 1)
    await one.says('/glist b', /Other/)
    await sleep(500); one.c.chat('/send all a'); await until('Other back', () => two.logins === 3)
    await plain.says('/glist', /no gate\.command\.glist/); await plain.says('/server', /servers \(2\)/i); await boss.says('/glist', /online/); await boss.says('/send all b', /no gate\.command\.send/)
    if (!real) { one.c.chat('/other thing'); await until('forwarded', () => seen.some(x => /other thing$/.test(x))); need('kept back', !seen.some(x => /^\/?(server|glist|send)/.test(x)), seen) }
    await sleep(500); for (const b of all) if (b.error || b.ended) throw b.error ?? new Error('ended ' + b.ended)
    console.log(`PASS commands ${real ? 'paper ' : ''}${version}${v >= 393 ? ` (${one.tree.nodes.length} nodes, ${plain.tree.nodes.length} from the server)` : ''}`); return true
  } catch (e) { console.log(`FAIL commands ${version}: ${e.message}\n   after ${log.slice(-6).join(', ')}\n   ${out.trim().split('\n').slice(-6).join('\n   ')}`); return false }
}
// Every node as a path from the root, with what it is. Redirects are named, not followed.
function paths (t) {
  const out = new Set(); const root = t.nodes[t.rootIndex]; const name = n => n.extraNodeData?.name ?? 'root'
  const walk = (n, at, depth) => { for (const i of n.children) { const c = t.nodes[i]; const path = `${at}/${name(c)}`; const f = c.flags; const r = c.redirectNode !== undefined ? name(t.nodes[c.redirectNode]) : ''
    out.add(`${path}|${JSON.stringify([f.command_node_type, f.has_command, c.extraNodeData?.parser, c.extraNodeData?.properties, c.extraNodeData?.suggestionType, r])}`); if (depth < 40) walk(c, path, depth + 1) } }
  walk(root, '', 0); return out
}
function scripted (version, data, port, seen) {
  const s = mc.createServer({ 'online-mode': false, port, host: '127.0.0.1', version, registryCodec: data.registryCodec || data.loginPacket?.dimensionCodec, hideErrors: true })
  s.on('playerJoin', c => {
    c.write('login', { gameMode: 0, dimension: 0, difficulty: 1, levelType: 'default', ...data.loginPacket, enforceSecureChat: false, entityId: 7, hashedSeed: [0, 0], maxPlayers: 5, viewDistance: 10, reducedDebugInfo: false, enableRespawnScreen: true, isDebug: false, isFlat: false })
    c.on('error', () => {}); const h = d => seen.push(d.message ?? d.command); for (const n of ['chat', 'chat_command', 'chat_command_signed']) c.on(n, h)
    const f = (type, has = 1, sug = 0, red = 0) => ({ unused: 0, allows_restricted: 0, has_custom_suggestions: sug, has_redirect_node: red, has_command: has, command_node_type: type })
    if (data.version.version >= 393) c.write('declare_commands', { rootIndex: 0, nodes: [
      { flags: f(0, 0), children: [1, 2, 3] }, { flags: f(1), children: [4], extraNodeData: { name: 'other' } }, { flags: f(1), children: [5], extraNodeData: { name: 'server' } },
      { flags: f(1, 0, 0, 1), children: [], redirectNode: 2, extraNodeData: { name: 'alias' } },
      { flags: f(2, 1, 1), children: [], extraNodeData: { name: 'n', parser: 'brigadier:integer', properties: { flags: { unused: 0, max_present: 1, min_present: 1 }, min: 1, max: 9 }, suggestionType: 'minecraft:ask_server' } },
      { flags: f(2), children: [], extraNodeData: { name: 'pos', parser: 'minecraft:block_pos' } }] })
    c.on('tab_complete', q => { if (data.version.version < 393) c.write('tab_complete', { matches: ['/other', '/zoo'].filter(w => w.startsWith(q.text)) }) })
  })
}
(async () => { const ok = await Promise.all(versions.map((v, i) => run(v, base + i * 10))); stop(ok.every(Boolean) ? 0 : 1) })()
