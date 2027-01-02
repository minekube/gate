// Asks a program to stop: SIGTERM, or Ctrl+C on Windows, where only a program with a console of its own (windowsHide) gets it
const { spawnSync } = require('child_process')
const press = `import ctypes, sys
k = ctypes.windll.kernel32; k.FreeConsole(); k.AttachConsole(int(sys.argv[1])); k.SetConsoleCtrlHandler(None, 1); k.GenerateConsoleCtrlEvent(0, 0)`
module.exports = (p, signal = 'SIGTERM') => { if (process.platform === 'win32') spawnSync('python', ['-c', press, String(p.pid)], { windowsHide: true }); else p.kill(signal) }
