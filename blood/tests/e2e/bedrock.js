// node bedrock.js GATE PORT ENGINE : a Bedrock bot joins two Paper servers through a real Geyser and the proxy
// ENGINE is geyserite, geyserlite or java. The programs are ../paper/geyser/{geyserite,geyserlite,geyser.jar}.
// The servers are real ones because Geyser speaks a newer version than scripted servers can.
const { spawn, spawnSync, execFileSync } = require('child_process'); const fs = require('fs')
// Runs in a network of its own, where Geyser's usual ports are free and nothing can ask Microsoft or GeyserMC.
if (!process.env.ALONE) process.exit(spawnSync('unshare', ['-rnm', 'sh', '-c', 'ip link set lo up && exec "$@"', 'sh', process.execPath, ...process.argv.slice(1)], { env: { ...process.env, ALONE: '1' }, stdio: 'inherit' }).status ?? 1)
const os = require('os'); os.release = () => '5.0.0' // raknet-native brings a program for Linux 5 and looks for one with the system's number
const bedrock = require('bedrock-protocol')
const [gate, base, engine] = [process.argv[2], +process.argv[3], process.argv[4]], version = process.argv[4] === 'geyserlite' ? '26.3' : '26.4.1' // what this Geyser speaks to servers
const name = `bedrock ${engine}`, dir = `${__dirname}/run/bedrock-${engine}`, sleep = ms => new Promise(r => setTimeout(r, ms)), programs = fs.realpathSync(`${__dirname}/../paper/geyser`)
const servers = `${__dirname}/../paper/run-${engine}`, clean = () => fs.rmSync(servers, { recursive: true, force: true }); clean()
fs.rmSync(dir, { recursive: true, force: true }); fs.mkdirSync(dir, { recursive: true })
const args = engine === 'geyserite' ? [] : standIn()
fs.writeFileSync(`${dir}/config.yml`, JSON.stringify({
  config: {
    bind: `127.0.0.1:${base}`,
    servers: { a: `127.0.0.1:${base + 1}`, b: `127.0.0.1:${base + 2}` },
    try: ['a'],
    forwarding: { mode: 'velocity', velocitySecret: 's3cret' },
    quota: { connections: { enabled: false }, logins: { enabled: false } },
    bedrock: {
      enabled: true,
      managed: {
        enabled: true, engine,
        java: { jarUrl: `file://${programs}/geyser.jar`, dataDir: `${dir}/java`, autoUpdate: false, extraArgs: args },
        geyserlite: { binaryPath: `${programs}/geyserlite`, extraArgs: args },
        geyserite: { binaryPath: `${programs}/geyserite`, dataDir: `${dir}/geyserite` },
        configOverrides: { advanced: { bedrock: { 'validate-bedrock-login': false } } }
      },
      geyserListenAddr: `127.0.0.1:${base + 3}`, floodgateKeyPath: `${dir}/key.pem`
    }
  },
  api: { enabled: true, bind: `127.0.0.1:${base + 4}` }
}))
if (engine === 'java') { fs.mkdirSync(`${dir}/java`); fs.copyFileSync(`${programs}/geyser.jar`, `${dir}/java/geyser-standalone.jar`) }

// Geyser and Geyserlite ask Microsoft for the keys of its accounts and do not start without an answer.
function standIn () {
  const host = 'client.discovery.minecraft-services.net', issuer = `https://${host}/`, pem = `${dir}/tls.pem`, trust = `${dir}/trust.p12`
  execFileSync('openssl', ['req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '2', '-subj', `/CN=${host}`, '-addext', `subjectAltName=DNS:${host}`, '-keyout', pem, '-out', `${dir}/cert.pem`], { stdio: 'ignore' })
  execFileSync('keytool', ['-importcert', '-noprompt', '-alias', 'a', '-file', `${dir}/cert.pem`, '-keystore', trust, '-storetype', 'PKCS12', '-storepass', 'changeit'], { stdio: 'ignore' })
  // Only these files say what names mean, not a resolver outside.
  for (const [file, text] of [['hosts', `127.0.0.1 localhost ${host}\n`], ['nsswitch.conf', 'hosts: files\n']]) { fs.writeFileSync(`${dir}/${file}`, text); execFileSync('mount', ['--bind', `${dir}/${file}`, `/etc/${file}`]) }
  const n = require('crypto').generateKeyPairSync('rsa', { modulusLength: 2048 }).publicKey.export({ format: 'jwk' })
  require('https').createServer({ key: fs.readFileSync(pem), cert: fs.readFileSync(`${dir}/cert.pem`) }, (q, r) => r.end(JSON.stringify(
    q.url.includes('/discovery/') ? { result: { serviceEnvironments: { auth: { prod: { serviceUri: issuer, issuer, playfabTitleId: '20CA2', eduPlayFabTitleId: '6955F' } } }, supportedEnvironments: { '1.0.0.0': ['prod'] } } }
      : q.url.includes('openid-configuration') ? { issuer, jwks_uri: `${issuer}keys`, id_token_signing_alg_values_supported: ['RS256'] } : { keys: [{ ...n, kid: 'a', use: 'sig', alg: 'RS256' }] }))).listen(443, '127.0.0.1')
  return [`-Djavax.net.ssl.trustStore=${trust}`, '-Djavax.net.ssl.trustStorePassword=changeit']
}

const proc = spawn(gate, ['-c', `${dir}/config.yml`], { cwd: dir }); let out = ''; proc.stderr.on('data', d => { out += d })
const papers = spawn(`${__dirname}/paper.sh`, [version, base, 'velocity'], { detached: true, env: { ...process.env, PAPER_RUN: `run-${engine}` } })
const end = (m, c) => { console.log(m); if (c) console.log(out.split('\n').slice(-60).join('\n')); try { process.kill(-papers.pid, 'SIGKILL') } catch {} proc.kill('SIGKILL'); if (!c) clean(); process.exit(c) }
setTimeout(() => end(`FAIL ${name}: timeout`, 1), 80000)
const until = async (what, f, s = 20) => { for (let i = 0; i < s * 40; i++) { const v = await f(); if (v) { console.log('ok', what); return v } await sleep(25) } end(`FAIL ${name}: timeout: ${what}`, 1) }
const has = (i, what) => { try { return fs.readFileSync(`${servers}/${version}-velocity-${i}/console.log`, 'utf8').includes(what) } catch { return false } }
const call = async (method, q = {}) => (await fetch(`http://127.0.0.1:${base + 4}/minekube.gate.v1.GateService/${method}`, { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(q) })).json()
;(async () => {
  proc.on('exit', c => end(`FAIL ${name}: the proxy exited with ${c}`, 1))
  await until('Geyser ready', () => /Geyser.* is ready|Done \(/.test(out), 30)
  await until('Paper ready', () => has(2, 'Done ('), 90)
  const ad = await bedrock.ping({ host: '127.0.0.1', port: 19132 }); console.log('ok status', JSON.stringify(ad))
  const bot = bedrock.createClient({ host: '127.0.0.1', port: 19132, username: 'Big Steve', offline: true, version: process.env.BEDROCK, skipPing: false })
  bot.on('session', () => { bot.profile.xuid = '2535412345678901' })
  let gone = ''; const lines = []; bot.on('error', e => { gone += `error ${e.message} ` }); bot.on('kick', p => { gone += `kick ${JSON.stringify(p)} ` }); bot.on('disconnect', p => { gone += `disconnect ${JSON.stringify(p)} ` }); bot.on('text', p => lines.push(p.message ?? ''))
  const say = message => bot.queue('text', { needs_translation: false, category: 'authored', type: 'chat', source_name: 'Big Steve', message, xuid: '', platform_chat_id: '', filtered_message: '' })
  bot.on('spawn', () => { bot.in = true })
  await until('join', () => { if (gone) end(`FAIL ${name}: ${gone}`, 1); return bot.in && has(1, '_Big_Steve') })
  const { players } = await call('ListPlayers'); console.log('ok player', JSON.stringify(players))
  if (players.length !== 1 || !players[0].bedrock) end(`FAIL ${name}: the API does not know the player`, 1)
  say('hello from a phone'); await until('chat', () => has(1, 'hello from a phone'))
  await call('ConnectPlayer', { player: '_Big_Steve', server: 'b' }); await until('switch', () => has(2, '_Big_Steve'))
  await sleep(1000); say('hello again'); await until('chat on b', () => has(2, 'hello again'))
  if (gone) end(`FAIL ${name}: ${gone}`, 1)
  proc.removeAllListeners('exit'); proc.on('exit', async c => {
    await sleep(300)
    let left = true; try { left = !!(await Promise.race([bedrock.ping({ host: '127.0.0.1', port: 19132 }), sleep(1500)])) } catch { left = false }
    end(c === 0 && !left && gone ? `PASS ${name}` : `FAIL ${name}: stop: exit ${c}, Geyser left ${left}, player told ${gone}`, c === 0 && !left && gone ? 0 : 1)
  }); proc.kill('SIGTERM')
})().catch(e => end(`FAIL ${name}: ${e.stack}`, 1))
