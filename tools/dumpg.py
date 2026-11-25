import json, sys
sys.path.insert(0, sys.argv[1])
from dump import dump_actions
from openstackclient import shell
s = shell.OpenStackShell()
p = s.build_option_parser("desc", "8.3.0")
a, m = dump_actions(p)
json.dump(dict(actions=a, mutex=m, description=p.description), sys.stdout, indent=1)
