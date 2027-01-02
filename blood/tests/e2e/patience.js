// node patience.js GATE PORT : the time to join does not run while the player reads a question of the server
const mc = require('minecraft-protocol'); const fs = require('fs'); const { spawn } = require('child_process')
const [gate, base] = [process.argv[2], +process.argv[3]]; const dir = `${__dirname}/run/patience`; fs.mkdirSync(dir, { recursive: true })
const version = '1.21.11', data = require('minecraft-data')(version), sleep = ms => new Promise(r => setTimeout(r, ms))
fs.writeFileSync(`${dir}/config.yml`, `config:\n  bind: 127.0.0.1:${base}\n  onlineMode: false\n  connectionTimeout: 1s\n  servers: {a: 127.0.0.1:${base + 1}}\n  try: [a]\n  quota: {connections: {enabled: false}, logins: {enabled: false}}\n`)
const proc = spawn(gate, ['-c', `${dir}/config.yml`]); let out = ''; proc.stderr.on('data', d => { out += d })
const end = (m, c) => { console.log(m); if (c) console.log(out); proc.kill('SIGKILL'); process.exit(c) }
setTimeout(() => end('FAIL patience: timeout', 1), 30000)
const uuid = '11111111-2222-3333-4444-555555555555'
const s = mc.createServer({ 'online-mode': false, port: base + 1, host: '127.0.0.1', version, registryCodec: data.loginPacket?.dimensionCodec, hideErrors: true })
s.on('connection', c => {
  const write = c.write.bind(c); let ask
  c.on('error', () => {})
  c.write = (name, d) => { // holds back the end of the configuration until the answer
    if (name !== 'finish_configuration') return write(name, d)
    ask = () => write(name, d)
    if (c.username === 'Pack') write('add_resource_pack', { uuid, url: 'http://127.0.0.1/a.zip', hash: '', forced: false, promptMessage: undefined })
    if (c.username === 'Conduct') write('code_of_conduct', { contents: 'be nice' })
  }
  c.on('resource_pack_receive', a => { if (a.result === 0) ask() }); c.on('accept_code_of_conduct', () => ask())
})
s.on('playerJoin', c => c.write('login', { ...data.loginPacket, entityId: 1, enforceSecureChat: false }))
const play = username => new Promise(resolve => {
  const t = Date.now(), c = mc.createClient({ host: '127.0.0.1', port: base, version, username, auth: 'offline', hideErrors: true }), done = r => { c.end(); resolve([r, Date.now() - t]) }
  c.on('add_resource_pack', async () => { c.write('resource_pack_receive', { uuid, result: 3 }); await sleep(4000); c.write('resource_pack_receive', { uuid, result: 0 }) })
  const write = c.write.bind(c); c.write = (name, d) => name === 'accept_code_of_conduct' ? setTimeout(() => write(name, d), 4000) : write(name, d) // it accepts at once by itself
  c.on('login', () => { const at = Date.now() - t; setTimeout(() => { c.end(); resolve(['joined', at]) }, 3000) }); // still there after the limit
  c.on('disconnect', () => done('kicked')); c.on('end', () => done('ended')); c.on('error', () => {})
})
;(async () => {
  while (!/listening/.test(out)) await sleep(20)
  const [pack, conduct, silent] = await Promise.all(['Pack', 'Conduct', 'Silent'].map(play))
  const ok = pack[0] === 'joined' && conduct[0] === 'joined' && silent[0] !== 'joined' && silent[1] < 3500
  end(`${ok ? 'PASS' : 'FAIL'} patience: pack ${pack}, conduct ${conduct}, silent server ${silent}`, ok ? 0 : 1)
})()
