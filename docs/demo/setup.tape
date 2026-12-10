# Shared hidden setup, sourced by the other demo tapes (not rendered on its own). It builds a throwaway
# repo in /tmp/demo: a gitignored .env (PORT=3000), a tiny web app that answers with its folder name and
# port (`./dev` starts it in the background), and a .claude folder so `treenv init` detects Claude Code.
# treenv's slot registry also lives in /tmp/demo, so running a tape never touches your own.
Hide
Type `export PS1='\[\e[32m\]\W\[\e[0m\] $ ' XDG_CONFIG_HOME=/tmp/demo/.config` Enter
Type `c() { printf '\n\e[1;96m▶ %s\e[0m\n\e[38;5;250m  %s\e[0m\n\n' "$1" "$2"; }` Enter
Type `rm -rf /tmp/demo && mkdir -p /tmp/demo && cd /tmp/demo && git init -q -b main myapp && cd myapp && mkdir .claude` Enter
Type `git config user.email demo@example.com && git config user.name demo` Enter
Type `printf '.env\n.pid\n' > .gitignore && printf 'PORT=3000\n' > .env` Enter
Type `printf '%s\n' 'require("http").createServer((q, s) => s.end(require("path").basename(process.cwd()) + " is on port " + process.env.PORT + "\n")).listen(process.env.PORT);' > server.js` Enter
Type `printf '#!/bin/sh\ncd "$(dirname "$0")" || exit 1\nset -a; . ./.env; set +a\nnode server.js >/dev/null 2>&1 &\necho $! > .pid\n' > dev && chmod +x dev` Enter
Type `git add .gitignore server.js dev && git commit -qm init` Enter
Wait
Show
