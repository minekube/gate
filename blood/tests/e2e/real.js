// node real.js VERSION PORT GATE MODE : a full bot against two Paper servers
const mineflayer = require('mineflayer'); const mc = require('minecraft-protocol'); const fs = require('fs'); const { spawn } = require('child_process')
const [version, base, gate, mode] = [process.argv[2], +process.argv[3], process.argv[4], process.argv[5]]
const botv = process.argv[6] || ({ "26.1.2": "26.1" }[version] ?? version)
const dir = `${__dirname}/run/real-${version}-${mode}`; fs.mkdirSync(dir, { recursive: true })
fs.writeFileSync(`${dir}/config.yml`, `config:
  bind: 127.0.0.1:${base}
  onlineMode: false
  forceKeyAuthentication: false
  quota: {connections: {enabled: false}, logins: {enabled: false}}
  servers: {a: 127.0.0.1:${base + 1}, b: 127.0.0.1:${base + 2}}
  try: [a, b]
  forwarding: {mode: ${mode}, velocitySecret: s3cret}
`)
let out = ''; const log = []
const papers = spawn(`${__dirname}/paper.sh`, [version, base, mode], { detached: true }); papers.stdout.on('data', d => { out += d })
const proc = spawn(gate, [`${dir}/config.yml`]); proc.stderr.on('data', d => { out += d })
const stop = c => { try { process.kill(-papers.pid, 'SIGKILL') } catch {} proc.kill('SIGKILL'); process.exit(c) }
const fail = m => { console.log(`FAIL ${version} ${mode}: ${m}\n   ${log.join('\n   ')}\n   ${out.trim().split('\n').slice(-12).join('\n   ')}`); for (const i of [1, 2]) try { console.log(fs.readFileSync(`${__dirname}/../paper/run/${version}-${mode}-${i}/console.log`, 'utf8').trim().split('\n').slice(-6).map(l => `   srv${i} ` + l.slice(0, 200)).join('\n')) } catch {} stop(1) }
proc.on('exit', c => { if (c !== null) fail('gate exited ' + c) })
const sleep = ms => new Promise(r => setTimeout(r, ms))
const until = async (what, f, ms = 20000) => { const t = Date.now(); while (!f()) { if (Date.now() - t > ms) fail('timeout: ' + what); await sleep(25) } log.push('ok ' + what) }
const up = async p => { for (let i = 0; i < 300; i++) { try { await mc.ping({ host: '127.0.0.1', port: p, version: botv, closeTimeout: 1000 }); return } catch { await sleep(300) } } fail('server not up ' + p) }
(async () => {
  await up(base + 1); await up(base + 2)
  const bot = mineflayer.createBot({ host: '127.0.0.1', port: base, version: botv, username: 'Tester', auth: 'offline', viewDistance: 'tiny' })
  let spawns = 0, ended = null; const lines = []
  bot._client.on('login', () => spawns++); bot.on('messagestr', m => lines.push(m)); bot.on('error', e => fail('bot error ' + e.stack)); bot.on('end', r => { ended = r }); bot.on('kicked', r => { log.push('kicked ' + JSON.stringify(r)); })
  const con = i => fs.readFileSync(`${__dirname}/../paper/run/${version}-${mode}-${i}/console.log`, 'utf8')
  await until('spawn on a', () => spawns === 1); await sleep(1500)
  if (ended) fail('ended ' + ended)
  if (!/Tester.*logged in with entity id/.test(con(1))) fail('not in console of a')
  bot.chat('hello there'); await until('chat echoed by a', () => lines.some(l => l.includes('hello there')))
  await until('ground', () => bot.entity.onGround && bot.blockAt(bot.entity.position.offset(0, -0.5, 0))?.name !== 'air')
  const x = bot.entity.position.x; bot.setControlState('forward', true); await sleep(1000); bot.setControlState('forward', false)
  if (Math.abs(bot.entity.position.x - x) + Math.abs(bot.entity.velocity.z) === 0 && bot.entity.position.z === 0) fail('did not move')
  bot.chat('/server b'); await until('spawn on b', () => /Tester.*logged in with entity id/.test(con(2)) && spawns >= 2); await sleep(1500)
  if (ended) fail('ended ' + ended)
  await until('ground on b', () => bot.entity.onGround && bot.blockAt(bot.entity.position.offset(0, -0.5, 0))?.name !== 'air')
  bot.chat('hello again'); await until('chat echoed by b', () => lines.some(l => l.includes('hello again')))
  for (let i = 0; i < 6; i++) { const n = spawns; bot.chat(i % 2 ? '/server b' : '/server a'); await until('switch ' + i, () => spawns > n); await sleep(400) }
  if (Object.keys(bot.players).join() !== 'Tester') fail('tab list ' + Object.keys(bot.players))
  await sleep(+process.env.HOLD || 1000)
  if (ended) fail('ended ' + ended)
  bot.quit(); await until('left', () => /Tester.*(left the game|lost connection)/.test(con(2)))
  console.log(`PASS real ${version} ${mode}`); stop(0)
})().catch(e => fail(e.stack))
