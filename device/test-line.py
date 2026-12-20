from pathlib import Path
import subprocess as sp,tempfile,os
script=Path(__file__).with_name('files').joinpath('ufi-line-check').read_text()
with tempfile.TemporaryDirectory() as tmp:
    d=Path(tmp)
    (d/'board').write_bytes(b'thwc,ufi003\0')
    (d/'marker').touch()
    (d/'uptime').write_text('180.0 0')
    script=script.replace('/proc/device-tree/compatible',tmp+'/board').replace('/etc/nassimhub/local-volte.enabled',tmp+'/marker').replace('/proc/uptime',tmp+'/uptime').replace('/run/ufi-',tmp+'/ufi-').replace('/usr/bin/qmicli','qmicli')
    mocks={
    'timeout':'shift; exec "$@"',
    'nft':'echo wwan',
    'sleep':':',
    'systemctl':'''case "$1" in show) echo inactive;; --no-block) echo restart >>actions;; esac''',
    'qmicli':'''case "$*" in
      *autoconnect*) echo "'disabled'";;
      *packet-service*) echo "'disconnected'";;
      *get-pin*) if [ "$MODE" = stuck ];then echo "error (37): 'UimUninitialized'"; exit 1;fi;;
      *card-status*) printf "Primary GW: slot '1', application '1'\\nSlot [1]:\\nCard state: 'present'\\nApplication type: 'usim'\\nApplication state: 'ready'\\n";;
      *power-off*) echo off >>actions;;
      *power-on*) echo on >>actions;;
    esac''',
    'mmcli':'''case "$*" in
      *voice-list*) if [ "$MODE" = call ];then echo active;else echo 'No calls were found';fi;;
      *"-m any"*) echo "modem.generic.state : registered";echo "modem.generic.sim : /org/freedesktop/ModemManager1/SIM/0";;
      *"-i "*) echo "sim.properties.operator-code : 46002"; if [ "$MODE" = present ];then echo 'sim.properties.iccid : fixture';else echo 'sim.properties.iccid : --';fi;;
    esac'''}
    for name,cmd in mocks.items():
        p=d/name;p.write_text('#!/bin/sh\n'+cmd+'\n');p.chmod(0o700)
    (d/'test.sh').write_text(script)
    for mode,expect in [('call',[]),('present',[]),('absent',['restart']),('stuck',['off','on','restart'])]:
        for p in d.glob('ufi-*'):p.unlink()
        (d/'actions').write_text('')
        for i in range(2):
            sp.run(['/bin/sh','test.sh'],env=dict(MODE=mode,PATH=tmp+':'+os.environ['PATH']),check=True,cwd=d,stdout=sp.DEVNULL)
        assert (d/'actions').read_text().splitlines()==expect,mode
        print(mode,'ok')
