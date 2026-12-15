"""python3 -I -m unittest discover -s deploy/vps/tests

The services' Redis configs (the VPS's and the self-hosted kit's): a write made in a MULTI/EXEC
outlives a restart. Redis replays the append-only file as the default user; a default user that may
not run the commands drops every transaction on load, and with it a player's identity keys."""
import re
import shutil
import subprocess
import tempfile
import time
import unittest
import uuid
from pathlib import Path

DEPLOY = Path(__file__).resolve().parent.parent.parent
CONFS = sorted((DEPLOY / "vps" / "config").glob("redis-*.conf")) + sorted(
    (DEPLOY / "self-hosted" / "templates").glob("redis-*.conf")
)
IMAGE = "redis:7.4"


def users(conf):
    """Each `user` line of the config by its name: its rules, the password left out."""
    found = {}
    for line in conf.read_text().splitlines():
        parts = line.split()
        if parts[:1] == ["user"] and len(parts) > 1:
            found[parts[1]] = [p for p in parts[2:] if not p.startswith(">")]
    return found


def service(conf):
    match = re.fullmatch(r"redis-(\w+)\.conf", conf.name)
    assert match, conf
    return match.group(1), users(conf)[match.group(1)]


class TestRedisConfigs(unittest.TestCase):
    def test_the_configs_are_found(self):
        self.assertEqual(len(CONFS), 4, CONFS)

    def test_the_default_user_is_off_and_may_replay_the_service_writes(self):
        for conf in CONFS:
            with self.subTest(conf=str(conf.relative_to(DEPLOY))):
                name, rules = service(conf)
                default = users(conf)["default"]
                self.assertIn("off", default)
                self.assertNotIn("on", default)
                self.assertFalse(any(r.startswith(">") or r == "nopass" for r in default))
                wanted = [r for r in rules if r != "on"]
                self.assertEqual([r for r in default if r != "off"], wanted, f"default must hold {name}'s rights")


@unittest.skipUnless(shutil.which("docker"), "needs docker")
class TestRedisReplaysTransactions(unittest.TestCase):
    def run_redis(self, etc, data):
        name = f"pc-redis-test-{uuid.uuid4().hex[:8]}"
        subprocess.run(
            ["docker", "run", "-d", "--rm", "--name", name, "-v", f"{data}:/data", "-v", f"{etc}:/etc/redis:ro",
             IMAGE, "redis-server", "/etc/redis/redis.conf"],
            check=True, capture_output=True,
        )
        self.addCleanup(subprocess.run, ["docker", "rm", "-f", name], capture_output=True)
        return name

    def cli(self, name, user, *args, stdin=None):
        for _ in range(50):
            r = subprocess.run(
                ["docker", "exec", "-i", name, "redis-cli", "--user", user, "--pass", "pw", "--no-auth-warning", *args],
                input=stdin, capture_output=True, text=True,
            )
            if "Connection refused" not in r.stdout + r.stderr and "LOADING" not in r.stdout:
                return r.stdout.strip()
            time.sleep(0.2)
        self.fail(f"redis in {name} did not answer")

    def test_a_transaction_outlives_a_restart(self):
        for conf in CONFS:
            with self.subTest(conf=str(conf.relative_to(DEPLOY))):
                user, _ = service(conf)
                with tempfile.TemporaryDirectory() as tmp:
                    etc, data = Path(tmp) / "etc", Path(tmp) / "data"
                    etc.mkdir()
                    data.mkdir(mode=0o777)
                    data.chmod(0o777)
                    # The config's rules as they are; the port, address and password of the test's own.
                    text = re.sub(r"(?m)^(bind|port|dir) .*$", "", conf.read_text())
                    text = re.sub(r"(?m)^(user \w+ on) >\S+", r"\1 >pw", text)
                    (etc / "redis.conf").write_text(text + "\nport 6379\nbind 127.0.0.1\ndir /data\n")
                    name = self.run_redis(etc, data)
                    self.cli(name, user, stdin="MULTI\nSET a 1\nSET b 1\nEXEC\n")
                    subprocess.run(["docker", "stop", name], check=True, capture_output=True)
                    name = self.run_redis(etc, data)
                    self.assertEqual(self.cli(name, user, "EXISTS", "a", "b"), "2")
                    subprocess.run(["docker", "rm", "-f", name], capture_output=True)
                    # The files are the container's user's: removed from inside.
                    subprocess.run(["docker", "run", "--rm", "-v", f"{data}:/data", IMAGE, "sh", "-c", "rm -rf /data/* /data/.[!.]*"], capture_output=True)


if __name__ == "__main__":
    unittest.main()
