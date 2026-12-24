"""Completions of Python code for PaneSSH's editor.

Runs on the server with the interpreter of the file's project, beside the
Jedi and Parso it came with, and answers requests, a line of JSON each, until
its input ends. Jedi reads the code of a project, it does not run it.
"""

import json
import os
import sys
import threading
import time

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)

import jedi  # noqa: E402

# How long the kinds of the names are looked up for: each is inferred, and
# names without one show as well.
KINDS_FOR = 0.35
MOST = 3000


class Server(object):
    def __init__(self):
        self.lock = threading.Condition()
        self.asked = None
        self.warm = []
        self.ended = False
        self.projects = {}
        jedi.settings.cache_directory = os.path.join(HERE, "cache")
        jedi.settings.call_signatures_validity = 30.0
        self.environment = jedi.create_environment(sys.executable, safe=False)

    def read(self):
        """Keeps the last request, as only its answer is still of use."""
        for line in iter(sys.stdin.buffer.readline, b""):
            try:
                request = json.loads(line.decode("utf-8"))
            except ValueError:
                continue
            with self.lock:
                if "warm" in request:
                    self.warm.extend((request.get("path", ""), n) for n in request["warm"])
                else:
                    self.asked = request
                self.lock.notify()
        with self.lock:
            self.ended = True
            self.lock.notify()

    def next(self):
        with self.lock:
            while self.asked is None and not self.warm and not self.ended:
                self.lock.wait()
            if self.asked is not None:
                request, self.asked = self.asked, None
                return request
            if self.ended:
                return None
            path, name = self.warm.pop(0)
            top = name.split(".")[0]
            return {"path": path, "src": "import %s\n%s." % (name, top), "line": 2, "col": len(top) + 1}

    def project(self, path):
        folder = os.path.dirname(path)
        if folder not in self.projects:
            self.projects[folder] = jedi.get_default_project(folder)
        return self.projects[folder]

    def complete(self, request):
        path = request["path"]
        script = jedi.Script(request["src"], path=path, environment=self.environment, project=self.project(path))
        names = script.complete(request["line"], request["col"])
        until = time.time() + KINDS_FOR
        items = []
        for name in names[:MOST]:
            kind = ""
            if time.time() < until:
                try:
                    kind = name.type
                except Exception:
                    pass
            items.append([name.name, kind])
        return items

    def run(self):
        reader = threading.Thread(target=self.read)
        reader.daemon = True
        reader.start()
        while True:
            request = self.next()
            if request is None:
                return
            answer = {"id": request.get("id", 0), "items": []}
            try:
                answer["items"] = self.complete(request)
            except Exception as err:
                answer["err"] = "%s: %s" % (type(err).__name__, err)
            if "id" in request:
                sys.stdout.write(json.dumps(answer, separators=(",", ":")) + "\n")
                sys.stdout.flush()


if __name__ == "__main__":
    server = Server()
    sys.stdout.write('{"ready":true}\n')
    sys.stdout.flush()
    server.run()
