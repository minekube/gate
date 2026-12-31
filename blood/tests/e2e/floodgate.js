// node floodgate.js GATE PORT : a script in Geyser's place brings Bedrock players, who move between a server with Floodgate and one without
const { spawn, spawnSync } = require('child_process')
// Runs without a network if the system lets it, so that nobody is asked for skins.
if (!process.env.ALONE) {
  const alone = spawnSync('unshare', ['-rn', 'true']).status === 0
  const env = { ...process.env, ALONE: '1' }, args = [process.execPath, ...process.argv.slice(1)]
  process.exit((alone ? spawnSync('unshare', ['-rn', 'sh', '-c', 'ip link set lo up && exec "$@"', 'sh', ...args], { env, stdio: 'inherit' }) : spawnSync(args[0], args.slice(1), { env, stdio: 'inherit' })).status ?? 1)
}
const mc = require('minecraft-protocol'); const fs = require('fs'); const net = require('net'); const crypto = require('crypto')
const [gate, base] = [process.argv[2], +process.argv[3]]; const dir = `${__dirname}/run/floodgate`; fs.mkdirSync(dir, { recursive: true })
const version = '1.21.4', data = require('minecraft-data')(version), sleep = ms => new Promise(r => setTimeout(r, ms))
const key = crypto.randomBytes(16); fs.writeFileSync(`${dir}/key.pem`, key)
fs.writeFileSync(`${dir}/config.yml`, `config:
  bind: 127.0.0.1:${base}
  servers: {knows: 127.0.0.1:${base + 1}, plain: 127.0.0.1:${base + 2}}
  try: [knows]
  forwarding: {mode: none}
  quota: {connections: {enabled: false}, logins: {enabled: false}}
  bedrock:
    enabled: true
    geyserListenAddr: 127.0.0.1:${base + 3}
    floodgateKeyPath: ${dir}/key.pem
    backendFloodgate: {enabled: true, allowedServers: [knows]}
api: {enabled: true, bind: 127.0.0.1:${base + 4}}
`)
const proc = spawn(gate, ['-c', `${dir}/config.yml`]); let out = ''; proc.stderr.on('data', d => { out += d })
const end = (m, c) => { console.log(m); if (c) console.log(out); proc.kill('SIGKILL'); process.exit(c) }
const check = (ok, what) => { if (!ok) end(`FAIL floodgate: ${what}`, 1) }
setTimeout(() => end('FAIL floodgate: timeout', 1), 30000)
const until = async (what, f) => { for (let i = 0; i < 400; i++) { const v = f(); if (v) return v; await sleep(20) } end(`FAIL floodgate: timeout: ${what}`, 1) }

const seal = (fields, k = key) => {
  const nonce = crypto.randomBytes(12), c = crypto.createCipheriv('aes-128-gcm', k, nonce)
  const sealed = Buffer.concat([c.update(fields.join('\0')), c.final(), c.getAuthTag()])
  return `^Floodgate^>${nonce.toString('base64')}!${sealed.toString('base64')}`
}
const open = text => {
  const [nonce, sealed] = text.slice(12).split('!').map(x => Buffer.from(x, 'base64')), d = crypto.createDecipheriv('aes-128-gcm', key, nonce)
  d.setAuthTag(sealed.subarray(-16)); return Buffer.concat([d.update(sealed.subarray(0, -16)), d.final()]).toString().split('\0')
}
const who = (name, xuid, linked = 'null') => ['3.0', name, xuid, 7, 'de_DE', 0, 3, '203.0.113.9', linked, 0, 1, 'code']
const joined = { knows: [], plain: [] }
for (const [i, name] of ['knows', 'plain'].entries()) {
  const s = mc.createServer({ 'online-mode': false, port: base + 1 + i, host: '127.0.0.1', version, registryCodec: data.loginPacket.dimensionCodec, hideErrors: true })
  s.on('connection', c => { c.on('error', () => {}); c.once('set_protocol', p => { c.asked = p.serverHost }) })
  s.on('playerJoin', c => { joined[name].push(c); c.write('login', { ...data.loginPacket, entityId: 1, enforceSecureChat: false }) })
}
const join = (host, port = base + 3) => {
  const c = mc.createClient({ version, username: 'ignored', auth: 'offline', hideErrors: true, fakeHost: host, connect: c => {
    const s = net.connect(port, '127.0.0.1'); s.once('connect', () => { if (port !== base) s.write('PROXY TCP4 203.0.113.9 127.0.0.1 5000 25567\r\n') }); c.setSocket(s)
  } })
  c.on('login', () => { c.in = true }); for (const e of ['disconnect', 'kick_disconnect']) c.on(e, p => { c.why = JSON.stringify(p.reason) }); c.on('end', () => { c.gone = true }); c.on('error', () => {})
  return c
}
const call = async (name, q = {}) => (await fetch(`http://127.0.0.1:${base + 4}/minekube.gate.v1.GateService/${name}`, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(q) })).json()
;(async () => {
  await until('start', () => out.includes('listening for Geyser') && out.match(/listening/g).length > 1)
  const sealed = seal(who('Big Steve!', '2535412345678901'))
  const steve = join(`play.example.com\0${sealed}`); await until('join', () => steve.in)
  const [at] = joined.knows
  check(at.username === '_Big_Steve_', `name ${at.username}`)
  check(at.asked.split('\0')[1] === sealed && open(at.asked.split('\0')[1])[2] === '2535412345678901', `the server with Floodgate got ${JSON.stringify(at.asked)}`)

  const { player } = await call('GetPlayer', { username: '_Big_Steve_' })
  const id = crypto.createHash('sha1').update('FloodgateXUID:2535412345678901').digest().subarray(0, 16); id[6] = id[6] & 15 | 80; id[8] = id[8] & 63 | 128
  check(player.id.replaceAll('-', '') === id.toString('hex'), `id ${player.id}`)
  check(JSON.stringify(player.bedrock) === JSON.stringify({ xuid: '2535412345678901', deviceOs: 'BEDROCK_DEVICE_OS_WINDOWS_UWP', language: 'de_DE', uiProfile: 'BEDROCK_UI_PROFILE_CLASSIC', inputMode: 'BEDROCK_INPUT_MODE_GAMEPAD', ...(player.bedrock?.linkedPlayer && { linkedPlayer: 'null' }) }), `API ${JSON.stringify(player)}`)
  steve.chat('/server plain'); await until('switch', () => joined.plain.length)
  check(!joined.plain[0].asked.includes('Floodgate'), `the server without Floodgate got ${JSON.stringify(joined.plain[0].asked)}`)

  const linked = join(`play.example.com\0${seal(who('Other', '77', 'JavaName;069a79f4-44e9-4726-a5be-fca90e38aaf5;00000000-0000-0000-0000-00000000004d'))}`); await until('linked join', () => linked.in)
  check(joined.knows[1].username === 'JavaName' && (await call('GetPlayer', { username: 'JavaName' })).player.id === '069a79f4-44e9-4726-a5be-fca90e38aaf5', `linked name ${joined.knows[1].username}`)

  const forged = join(`play.example.com\0${seal(who('Evil', '9'), crypto.randomBytes(16))}`); await until('refusal', () => forged.gone)
  check(/bedrock hostname/.test(forged.why) && /same Floodgate key/.test(out) && !forged.in, `forged: ${forged.why}`)
  // On the port for everyone the same text proves nothing: the login wants a Mojang account.
  const front = join(`play.example.com\0${sealed}`, base); await sleep(700)
  check(!front.in && joined.knows.length === 2, 'a player got in through the front with Floodgate data')
  check(!out.includes('2535412345678901'), 'the log names a player\'s Xbox id')
  end('PASS floodgate: joins, linked accounts, switches, the API and refusals', 0)
})()
