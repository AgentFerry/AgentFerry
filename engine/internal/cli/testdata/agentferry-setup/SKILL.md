---
name: agentferry-setup
description: Set up and manage agentferry (github.com/agentferry/agentferry) for what the user wants through its `agentferry` command — add a vendor's API key or a subscription, point Claude Code, Codex, OpenCode or another agent at a model, build and change routing groups with fallbacks and rules (by time of day, length, image, folder or compaction), install, sign in to and configure plugins, give other devices gateway keys with budgets, rename, price or turn off models, and give every agent the same MCP servers, instructions and web search. Use when the user asks to configure, set up, manage or change agentferry (配置 agentferry / 设置 agentferry / 管理 agentferry / 加供应商 / 调路由 / 配插件), or describes a setup in their own words ("use DeepSeek in Claude Code", "cheaper model during peak hours", "fall back to my relay when Claude runs out").
---

# Set agentferry up

[agentferry](https://github.com/agentferry/agentferry) puts every model the user has (subscriptions,
coding plans, API keys) behind one local gateway and points their agents
at it. Everything its app does has a `agentferry` command. Turn what the
user asks for into those commands, run them, and show what changed.

## Before anything

1. Find the command: `agentferry --version`. If it isn't found, the app can put
   it on the PATH (Settings › About › Command line › Add to PATH), or run the
   app's own program: `/Applications/agentferry.app/Contents/MacOS/agentferry` on a
   Mac, `%LOCALAPPDATA%\agentferry\agentferry.exe` on Windows.
2. Read what is there before changing it:

   ```sh
   agentferry ls            # the agents here, and the model each is on
   agentferry providers     # vendors and keys
   agentferry accounts      # signed-in subscriptions
   agentferry groups        # routing groups
   agentferry models        # every model an agent can pick, as provider/model
   ```

3. Check the exact form of a command with `agentferry <command> --help` (or
   `agentferry help` for all of them). `-h` or `--help` anywhere only prints
   help and changes nothing. If a command or option below is refused as
   unknown, the user's agentferry is older: `agentferry update` installs the newest,
   after asking them.

## How to work

- Do what the user asked and nothing more. Don't change an agent, group or
  key they didn't mention.
- Ask first, saying exactly what will change, and wait for a yes:
  - before anything that removes or replaces (`rm`, `default`, `off`,
    `group add` with a name already in use, `provider models <id> <ids…>`,
    which replaces the list, `model disable`);
  - before changing what the user's other agents run on: another agent's
    model, a routing group an agent uses (`agentferry ls` shows which), a
    provider or plugin they reach, `visible`, or a Library change for
    several agents.
  Being asked to remove something is not the yes yet: look up what goes
  with it (its keys, the groups and agents that use it), tell the user, and
  ask. Adding something new that nothing uses yet needs no question.
- Before a larger setup, `agentferry save before-setup` keeps every agent's
  settings as a profile; `agentferry use before-setup` puts them back.
- After each change, show the result (`agentferry group <id>`, `agentferry <agent>`,
  `agentferry providers`) in a line or two, not the whole output.
- Use the commands, never edit agentferry's own files (`providers.json`,
  `library.json` and the rest): the commands check values, lock the files
  and write the agents' configs to match.
- An agent reads its model at start. After pointing one at a new model, tell
  the user to restart it; if it is the agent you are running in, the change
  takes effect in its next session.
- An API key goes on the command line as the user gave it. Don't repeat it
  back, and never write it into a file in a project.

## Models and keys

Model ids are `provider/model`, as `agentferry models` lists them (a bare model
id works when one provider serves it). A routing group is `group/<id>`.

```sh
agentferry presets                              # vendors agentferry knows: just add a key
agentferry provider add deepseek sk-…           # a preset; again adds a second one (deepseek-2)
agentferry provider add "My Relay" url=https://relay.example.com/v1 key=sk-…        # any OpenAI-compatible API
agentferry provider add "Own Claude" anthropic=https://gw.example.com key=sk-…      # an Anthropic-compatible one
agentferry provider add ollama url=http://127.0.0.1:11434/v1                        # a local model server
agentferry provider test <id>                   # send a tiny request to each endpoint
agentferry provider models <id>                 # fetch its model list again
agentferry provider models <id> model-a model-b # the models it serves, when the vendor has no list
agentferry provider fallback <id> <provider/model>…   # where requests go when it is out of quota or down
agentferry provider off|on <id>                 # stop using it, kept; or use it again
```

`agentferry provider --help` lists every `k=v` a custom vendor takes (headers,
balance endpoint, context length, user agent).

Subscriptions are signed in through the browser, by the user:

```sh
agentferry accounts add claude      # or codex, gemini, antigravity
agentferry accounts add copilot
agentferry plugin add <name>        # a community plugin's subscription (agentferry plugin --help)
agentferry plugin login <provider>
```

Start the sign-in and tell the user to finish it in the window that opens.
Never ask for, type or keep a password: the vendor's own page takes it.
To limit a subscription account: `agentferry provider account-cap <id> <account> 70`
(use up to 70% of each window), `agentferry provider rpm <id> 20`.

## Point an agent at a model

```sh
agentferry agents                         # every agent agentferry supports
agentferry models claude                  # what Claude Code can pick, and why others aren't
agentferry claude deepseek/deepseek-chat  # set its model (also: codex, gemini, opencode, pi, …)
agentferry codex effort high              # another field (agentferry codex --help lists them)
agentferry claude default                 # take agentferry out: back to what it had before
```

Subagents can have a model of their own. Set it here rather than asking the
lead agent to name a model each time, which it does only sometimes:

```sh
agentferry codex subagent_model deepseek/deepseek-chat   # every Codex subagent, whatever its lead asks for
agentferry codex subagent_model group/cheap              # or a routing group
agentferry codex subagent_model default                  # back to the lead's pick
agentferry codex subagent_effort low                     # their reasoning effort
agentferry claude subagent deepseek/deepseek-chat        # Claude Code's subagents
```

## Routing groups

A group is several models an agent picks as one. `routing=order` tries them
in order (the next when one can't answer); `smart` (default) prefers the
subscription renewing soonest; `usage`, `pace`, `rotate`, `weight` and
`manual` are in `agentferry group --help`.

```sh
agentferry group add "Opus anywhere" models=claude/claude-opus-5-5,openrouter/anthropic/claude-opus-5.5 routing=order
agentferry group set opus-anywhere models+=deepseek/deepseek-chat   # append; models-= drops one
agentferry group set opus-anywhere stays=session                    # keep a conversation on one account
agentferry group add free-pool models='openrouter/*:free' routing=order   # a pattern; quote it
agentferry group template                     # ready-made groups from the user's own models
agentferry claude group/opus-anywhere         # an agent uses the group
```

`group add` with a name already in use replaces that group; check
`agentferry groups` first. `agentferry group template <kind>` makes the group at
once, so list the kinds and ask before making one.

Rules decide which model a turn goes to first. The first rule that matches
wins; the group's other models stay behind it as fallbacks.

```sh
agentferry group rule add <group> use=<model> time=09:00-18:00 days=mon-fri tz=Asia/Shanghai   # peak hours elsewhere
agentferry group rule add <group> use=<model> time=09:00-18:00@Asia/Shanghai                   # the same zone, written after the hours
agentferry group rule add <group> pause=<model> time=22:00-08:00     # leave a model out overnight
agentferry group rule add <group> use=<model> tokens=200k            # long requests
agentferry group rule add <group> use=<model> images                 # requests with an image
agentferry group rule add <group> use=<model> compact                # an agent's compaction summary
agentferry group rule add <group> use=<model> folders=~/work/acme    # one project
agentferry group rule add <group> use=<model> agents=codex           # one agent
agentferry group rule add <group> use=<model> intent="a quick question" classifier=<small model>
agentferry group rule <group>             # the rules, numbered
agentferry group rule rm <group> <n>
agentferry group rule mv <group> <n> <to>
```

`<model>` must be one of the group's models. Without `tz=`, times are on
the clock of the computer agentferry runs on. `agentferry group rule --help` has
every condition.

## Other devices, people and budgets

Other computers and apps reach the gateway with a gateway key, once
Settings › Network and sharing › Share on local network is on.

```sh
agentferry gateway-key add laptop                 # prints the new key
agentferry gateway-key list
agentferry gateway-key limit <id> month --cost 20 # a budget in USD; day, week, month, 10d, 5h
agentferry gateway-key limit <id> add day --tokens 2m   # one more limit; every one must have room
agentferry gateway-key models <id> 'deepseek/*' group/daily   # only these models
agentferry gateway-key limit <id> off
```

A Claude, ChatGPT or other subscription is for its owner's own use. Never
set up a key that lets another person use one: hold any key you make for
someone else to API-key providers with `gateway-key models`.

## Models agents are shown

```sh
agentferry model name deepseek/deepseek-chat "DS Chat"   # the name it goes by everywhere
agentferry model disable '*preview*'                     # refused on every route; agentferry model enable undoes it
agentferry model price my-relay/gpt-x 1,4,0.1,1.25       # USD per 1M: input, output, cache read, cache write
agentferry model context my-relay/claude-opus-5-5 1m
agentferry model tier <provider/model> fast              # the vendor's fast tier for it (agentferry model tier --help)
agentferry visible zed deepseek,daily                    # an agent shown only these providers, families or groups
agentferry visible zed all
```

## Plugins

Plugins add subscriptions (community sign-ins), OpenCode provider plugins,
pi packages and gateway middleware. agentferry's own features (Sessions,
Library, routing groups…) are built-in plugins.

```sh
agentferry plugin list                          # installed plugins, on or off
agentferry plugin add <name>                    # a community plugin by name, an npm package, github:owner/repo or a path
agentferry plugin login <provider> --no-open    # sign in to a provider it adds; prints the link for the user to open
agentferry plugin on|off <name>
agentferry plugin options <name>                # what it is handed; agentferry plugin options <name> '<json>' sets it
agentferry plugin update                        # the newest version of each
agentferry plugin autoupdate <name> on|off|default
agentferry plugin builtin                       # agentferry's built-in plugins; builtin on|off <id>
```

`plugin rm`, `plugin logout`, `plugin off`, `plugin builtin off` and
`plugin preset` take something away from every agent: ask first.

## Everything agents share

```sh
agentferry library                                       # what each agent is given
agentferry library mcp add context7 https://mcp.context7.com/mcp agents=claude,codex
agentferry library mcp add <name> <command> <args…>      # a stdio server
agentferry library instructions set notes.md             # instructions every agent reads (- for stdin)
agentferry library instructions agents claude,codex
agentferry library skill agents <skill> claude,codex     # skills are added from the app's Library › Market
agentferry search add tavily tvly-…                      # web search for models that can't search themselves
agentferry search add you                                # You.com, free with no key
```

## A agentferry on another computer

The `agentferry` command manages the agentferry on the computer it runs on. For a
agentferry elsewhere (a server, another machine on the network), use its
Management API, and only with a gateway key its owner made able to manage
it: on that computer, `agentferry gateway-key admin <id> local|any`, or the
key's menu › Advanced in the app. Never turn that on yourself, and keep the
key out of files and output.

```sh
B=http://<host>:17625/v1/agentferry/admin   # ask for the address; KEY is the user's
curl -s $B/providers -H "Authorization: Bearer $KEY"
curl -s $B/routing-groups -H "Authorization: Bearer $KEY"
curl -s $B/routing-groups/team -H "Authorization: Bearer $KEY"
curl -s -X POST $B/routing-groups/create -H "Authorization: Bearer $KEY" \
  -d '{"id":"team","name":"Team","members":["deepseek/deepseek-chat","glm/glm-5.3"]}'
curl -s -X POST $B/routing-groups/update -H "Authorization: Bearer $KEY" \
  -d '{"id":"team","members":["glm/glm-5.3","deepseek/deepseek-chat"]}'   # only the fields sent change
```

A member is `provider/model`, `provider/model#<account>` or `group/<id>`.
Saved keys and sign-ins are never served. The whole API is in
https://github.com/agentferry/agentferry/docs/remote.html#admin; the same ask-first rules hold.

## Running and keeping it

```sh
agentferry healthcheck                 # exit 0 when the gateway answers
agentferry daemon install              # a server: the gateway as a service, started at boot or login
agentferry web --lan                   # the app's window in a browser, for a machine without a desktop
agentferry backup <file>               # everything in one file, sealed with a passphrase; agentferry restore <file>
agentferry webdav on <address>         # the same setup on every computer (also s3, github)
agentferry usage 7d                    # what each agent, model and account used
agentferry quota                       # what is left of each subscription and key
```

## Don't

- Don't run `agentferry quota reset` (it spends one of a Codex account's resets),
  `agentferry library skill rm --all`, `agentferry group auto off`, `agentferry provider rm`,
  `agentferry accounts import` (it signs the other tool out) or
  `agentferry daemon install` unless the user asked for exactly that and said
  yes once you told them what it does.
- Don't sign the user in or out of anything, or switch the account an agent
  is signed in to, without asking.
- Don't run agentferry with sudo.
