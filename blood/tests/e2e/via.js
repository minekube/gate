// node via.js GATE PORT VERSION MODE ENGINE : bots of many versions on two real Paper servers of one version, behind Vivianite or vialite.
// Downloads it into ../paper/cache.
const mineflayer = require('mineflayer'); const mc = require('minecraft-protocol'); const fs = require('fs'); const net = require('net'); const { spawn, execFileSync } = require('child_process')
const [gate, base, version, mode, engine] = [process.argv[2], +process.argv[3], process.argv[4], process.argv[5], process.argv[6]]
// Velocity forwarding needs clients from 1.13 on, as in Gate. vialite v0.3.15 loses clients 1.20.2 to 1.21.11 on 26.4.1.
const VERSIONS = [...(mode === 'velocity' ? [] : ['1.8.8', '1.12.2']), '1.16.5', '1.18.2', ...(engine === 'vialite' && version === '26.4.1' ? [] : ['1.20.4', '1.21.4', '1.21.11']), '26.1']
// An address of its own, whose ports no connection between other programs can take.
const H = '127.0.0.9'
const dir = `${__dirname}/run/via-${engine}-${version}`; fs.rmSync(dir, { recursive: true, force: true }); fs.mkdirSync(dir, { recursive: true })
const paper = fs.realpathSync(`${__dirname}/../paper`); const cache = paper + '/cache'; const run = `${paper}/run-via-${engine}`
fs.writeFileSync(`${dir}/config.yml`, `config:
  bind: ${H}:${base}
  onlineMode: false
  forceKeyAuthentication: false
  connectionTimeout: 10s
  quota: {connections: {enabled: false}, logins: {enabled: false}}
  servers: {a: ${H}:${base + 1}, b: ${H}:${base + 2}}
  try: [a]
  forwarding: {mode: ${mode}, velocitySecret: s3cret}
  via: {enabled: true, engine: ${engine}, bind: '${H}:0', maxDynamicBackends: 1, dynamicBackendMemoryMB: 128}
api: {enabled: true, bind: ${H}:${base + 3}}
`)
const clean = () => { for (const i of [1, 2]) fs.rmSync(`${run}/${version}-${mode}-${i}`, { recursive: true, force: true }) }
clean(); let out = ''
const papers = spawn(`${__dirname}/paper.sh`, [version, base, mode], { detached: true, env: { ...process.env, PAPER_RUN: `run-via-${engine}`, PAPER_EXTRA: `server-ip=${H}` } }); papers.stdout.on('data', d => { out += d })
const env = { ...process.env, XDG_CACHE_HOME: cache, TMPDIR: dir, GATE_LOOPBACK_PORT_RANGE: `${base + 10}-${base + 99}` }
const proc = spawn(gate, [`${dir}/config.yml`], { env }); proc.stderr.on('data', d => { out += d })
const sleep = ms => new Promise(r => setTimeout(r, ms))
const con = i => { try { return fs.readFileSync(`${run}/${version}-${mode}-${i}/console.log`, 'utf8') } catch { return '' } }
const stop = c => { try { process.kill(-papers.pid, 'SIGKILL') } catch {} proc.kill('SIGKILL'); if (!c) clean(); process.exit(c) }
const fail = m => { console.log(`FAIL via ${engine} ${version} ${mode}: ${m}\n   ${out.trim().split('\n').slice(-25).join('\n   ')}`); for (const i of [1, 2]) console.log(con(i).trim().split('\n').slice(-6).map(l => `   srv${i} ` + l.slice(0, 200)).join('\n')); stop(1) }
const need = (what, ok, more = '') => { if (!ok) fail(`${what} ${typeof more === 'string' ? more : JSON.stringify(more)}`) }
const until = async (what, f, ms = 20000) => { const t = Date.now(); while (!f()) { if (Date.now() - t > ms) fail('timeout: ' + what); await sleep(25) } }
let killed = false; proc.on('exit', c => { if (!killed) fail('gate exited ' + c) })
// The running translators of the proxy, by process id.
const children = () => { try { return execFileSync('pgrep', ['-f', `^${cache}/${engine}.*${dir}`]).toString().trim().split('\n').map(Number) } catch { return [] } }
const call = async (method, q) => (await fetch(`http://${H}:${base + 3}/minekube.gate.v1.GateService/${method}`, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(q) })).json()
const text = r => JSON.stringify(r)
function join (v, name, from) {
  const b = mineflayer.createBot({ host: H, port: base, version: v, username: name, auth: 'offline', viewDistance: 'tiny', connect: c => c.setSocket(net.connect({ host: H, port: base, localAddress: from })) })
  b.lines = []; b.joins = 0
  b._client.on('login', () => b.joins++); b.on('messagestr', m => b.lines.push(m)); b.on('error', e => { if (e.name !== 'PartialReadError') b.gone ??= 'error ' + e.message }); b.on('end', r => { b.gone ??= r }); for (const n of ['disconnect', 'kick_disconnect']) b._client.on(n, p => { b.gone = text(p.reason) })
  return b
}
async function play (v, i) {
  const name = 'V' + v.replaceAll('.', '_'); const from = `127.0.0.${10 + i}`; let b = join(v, name, from)
  const ok = async (what, f) => { await until(`${v} ${what} (${b.gone})`, () => b.gone || f()); need(`${v} ${what}`, !b.gone, b.gone) }
  // The ground of these flat worlds is below 0, where clients before 1.18 see nothing.
  const stands = () => /^1\.(8|12|16)\./.test(v) || b.entity?.onGround && b.blockAt(b.entity.position.offset(0, -0.5, 0))?.name !== 'air'
  const entered = s => new RegExp(`${name} ?\\[/${from}:\\d+\\] logged in`).test(con(s))
  // Paper at times forgets a keep-alive it sent just before the player enters, and drops the player for the answer.
  const forgot = () => con(1).includes(`Disconnecting ${name} for sending keepalive response`)
  await until(`${v} on a`, () => b.gone || b.joins > 0 && entered(1)); await sleep(300)
  if (b.gone && forgot()) { console.log(`   ${v} joins again: Paper forgot its keep-alive`); b = join(v, name, from) }
  await ok('on a, with its own address', () => b.joins > 0 && entered(1)); await ok('stands on a', stands)
  b.chat('hello from ' + name); await ok('chat', () => con(1).includes('hello from ' + name) && b.lines.some(l => l.includes('hello from ' + name)))
  const n = b.joins; b.chat('/server b'); await ok('on b', () => entered(2) && (b.joins > n || b.lines.length)); await sleep(700); await ok('stands on b', stands)
  b.chat('bye from ' + name); await ok('chat on b', () => con(2).includes('bye from ' + name))
  return b
}
(async () => {
  await until('servers', () => [1, 2].every(i => con(i).includes('Done (')), 60000)
  const bots = await Promise.all(VERSIONS.map(play))
  // A server that is added while the proxy runs has a program of its own.
  need('one program', children().length === 1, children()); const first = children()[0]
  const r = await call('RegisterServer', { name: 'c', address: `${H}:${base + 1}` }); need('RegisterServer', !r.code, r); need('two programs', children().length === 2, children())
  const added = children().find(p => p !== first); const args = fs.readFileSync(`/proc/${added}/cmdline`, 'utf8'); const data = p => fs.readFileSync(`/proc/${p}/limits`, 'utf8').match(/Max data size +(\S+)/)[1]
  if (engine === 'vialite') need('memory limit', args.includes('-Xmx128m') && !fs.readFileSync(`/proc/${first}/cmdline`, 'utf8').includes('-Xmx'), args)
  else need('memory limit', data(added) === String(128 << 20) && data(first) === 'unlimited' && fs.readFileSync(`/proc/${added}/oom_score_adj`, 'utf8').trim() === '1000', data(added))
  const over = await call('RegisterServer', { name: 'd', address: `${H}:${base + 2}` }); need('limit', over.code === 'invalid_argument' && over.message.includes('the limit of 1 translated servers is reached'), over)
  need('d is gone', (await call('ListServers', {})).servers.length === 3)
  const names = () => con(1).match(/logged in with entity/g).length
  for (const b of [bots[0], bots.at(-1)]) { const n = names(); b.chat('/server c'); await until('on c', () => names() > n || b.gone); need('on c', !b.gone, b.gone); await sleep(300) }
  await call('UnregisterServer', { name: 'c' }); await until('its program ends', () => children().length === 1)
  // The program of the other servers dies: players are told, and it starts again.
  for (const b of bots) b.quit()
  process.kill(first, 'SIGKILL'); await until('the log says so', () => out.includes(`${engine}: it was ended by signal 9`)); await sleep(300)
  const refused = join('26.1', 'Refused', '127.0.0.1'); await until('refused', () => refused.gone); need('refused', refused.gone.includes('version translation is down, it was ended by signal 9'), refused.gone)
  await until('a new program', () => children().length === 1); await sleep(1200)
  const last = join(VERSIONS[0], 'Last', '127.0.0.1'); await until('joins again', () => last.joins || last.gone); need('joins again', !last.gone, last.gone)
  // Nothing stays when the proxy is killed.
  killed = true; proc.kill('SIGKILL'); await until('no program left', () => children().length === 0, 12000)
  need('no config left', !fs.readdirSync(dir).some(f => f.endsWith('.json')), fs.readdirSync(dir))
  console.log(`PASS via ${engine} ${version} ${mode}: ${VERSIONS.join(' ')}`); stop(0)
})().catch(e => fail(e.stack))
