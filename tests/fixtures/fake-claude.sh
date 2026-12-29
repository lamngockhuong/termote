#!/usr/bin/env bash
# Stands in for Claude Code in the chat view E2E (Linux) and in the performance
# measurement's demo (Linux and macOS, whose bash is 3.2: nothing is typed into
# it there). It records its start time as Claude Code does on each system.
#
# It writes what Termote reads from a real Claude Code: a session file
# <CLAUDE_CONFIG_DIR>/sessions/<pid>.json (sessionId, status, procStart,
# pidDomain) and a transcript <CLAUDE_CONFIG_DIR>/projects/<cwd>/<id>.jsonl.
# The screens it draws are the recordings the server's detector is tested
# with (server/testdata/claude/screens), so the two cannot drift apart.
#
#   idle        the input box, empty or holding what was pasted into it; a
#               path to an image file pasted alone becomes "[Image #N]"
#               (N keeps counting, as in Claude Code), sent with the message
#               as an image part
#   Ctrl+C      clears the input box
#   Enter       records the draft as a user turn, then answers it:
#               "permission" in it opens the Bash permission dialog (with
#               "steps" in it too, after two commands that ran, so the call
#               waiting on the dialog is the third step of a run),
#               "toppings" the multiSelect question (answerable only here),
#               "order" a wizard of two single-choice questions and Submit,
#               "extras" a wizard with a multiSelect tab (Milk toggles; the
#               arrows move between tabs along the recorded path),
#               "layout" a question with previews (a digit moves the
#               pointer, Enter picks),
#               "color" a single question whose free-text option (4) takes
#               a pasted answer, Enter submitting it,
#               "subagents" starts two background subagents (their meta and
#               conversation files): one ends at once with the transcript's
#               queue-operation notification, the other keeps running,
#               "slow" works for a few seconds (FAKE_CLAUDE_SLOW, default 5)
#               under the recorded working line before it answers; an Esc
#               meanwhile interrupts it (a user entry "[Request interrupted
#               by user]", then idle), other keys are dropped,
#               "touch files" changes two files in its directory as tool
#               calls: an Edit of touched-edit.txt (a line added) and a Write
#               of touched-new.txt, each with its result, plus an Edit of
#               touched-failed.txt whose result is an error (nothing changed),
#               "usage" answers with a message of two blocks (two rows of
#               one message.id, as Claude Code writes them) carrying a fixed
#               model and usage: 1000 input, 200000 cache read, 5000 cache
#               write, 2000 output tokens,
#               "questions" runs a five-line command (folded to three in the
#               Chat), then asks two numbered questions and one more message,
#               "background" starts a command in the background and ends
#               the turn while it runs (the recorded line "· 1 shell still
#               running" from then on; with "three" in it too, three
#               commands and that line saying "3 shells"),
#               "writing" draws a reply row by row over the recorded
#               working line (FAKE_CLAUDE_WRITE_STEP seconds apart, default
#               1.5), then writes it to the transcript,
#               "work" runs four commands one after another under the
#               recorded working line, FAKE_CLAUDE_WORK_STEP seconds apart
#               (default 2), the third failing, then answers,
#               anything else gets an echo reply
#   1/2/3, Esc  answer or cancel an open dialog (on a wizard, a digit answers
#               the tab open and moves to the next one)
#   ←/→         move between the tabs of a wizard
#
#   /exit       quits as Claude Code does: the session ends (here its file
#               goes, so Termote no longer reports the agent), then the
#               process takes FAKE_CLAUDE_EXIT_DELAY seconds (default 0) to end
#
# Environment: CLAUDE_CONFIG_DIR (required), FAKE_CLAUDE_SESSION (session id,
# default a fixed UUID), FAKE_CLAUDE_REGISTER_DELAY (seconds before the
# session file is first written, default 0: Termote sees the process before
# it sees the agent), FAKE_CLAUDE_TITLE (the terminal title it sets once
# registered, as Claude Code names the conversation: "✳ <topic>").
#
# Arguments, as Claude Code takes them: --resume <id> continues that session
# (its transcript is appended to, nothing seeded); with --fork-session the
# conversation so far is copied to a new session id, appended to from then;
# --permission-mode <m> and --dangerously-skip-permissions are taken and
# change nothing; a prompt (after --, or the first argument that is no option) is sent as
# the first message once the input box shows, as if typed and entered.
set -u
export LC_ALL=C.UTF-8

# How long a read waits for a key. macOS' bash 3.2 refuses a fraction: the
# read then fails at once, and the loop below never rests.
wait_idle=0.5 wait_key=0.2 wait_esc=0.05
[ "${BASH_VERSINFO[0]}" -ge 4 ] || wait_idle=1 wait_key=1 wait_esc=1

dir=${CLAUDE_CONFIG_DIR:?CLAUDE_CONFIG_DIR must be set}
here=$(cd "$(dirname "$0")" && pwd)
screens="$here/../../server/testdata/claude/screens"
sid=${FAKE_CLAUDE_SESSION:-6f1c2a4e-8b3d-4c5e-9f70-1a2b3c4d5e6f}
resume=""
fork=""
prompt=""
while [ $# -gt 0 ]; do
  case $1 in
    --resume) resume=${2:?--resume needs a session id}; shift ;;
    --fork-session) fork=1 ;;
    # A permission mode: its value is not a prompt
    --permission-mode) shift ;;
    --) prompt=${2-}; break ;;
    -*) ;;
    *) prompt=$1; break ;;
  esac
  shift
done
[ -n "$resume" ] && sid=$resume
pid=$$

domain=""
if [ -r "/proc/$pid/stat" ]; then
  # Field 22 of /proc/<pid>/stat, counted after the command name.
  stat=$(cat /proc/$pid/stat)
  set -- ${stat##*) }
  proc_start=${20}
  if [ -r /etc/machine-id ]; then
    domain="linux:$(tr -d '\n' </etc/machine-id):$(readlink /proc/$pid/ns/pid)"
  fi
else
  # macOS: ps' lstart in the C locale and UTC
  proc_start=$(LC_ALL=C TZ=UTC ps -o lstart= -p "$pid" | sed 's/ *$//')
fi

project="$dir/projects/$(printf '%s' "$PWD" | tr -c 'A-Za-z0-9' '-')"
journal="$project/$sid.jsonl"
mkdir -p "$dir/sessions" "$project"
if [ -n "$fork" ] && [ -n "$resume" ]; then
  # A new session that starts with the old one's conversation
  sid=$(cat /proc/sys/kernel/random/uuid 2>/dev/null || uuidgen | tr A-F a-f)
  [ -f "$journal" ] && cp "$journal" "$project/$sid.jsonl"
  journal="$project/$sid.jsonl"
fi

json_str() {
  local s=$1
  s=${s//\\/\\\\}
  s=${s//\"/\\\"}
  s=${s//$'\n'/\\n}
  s=${s//$'\r'/\\r}
  s=${s//$'\t'/\\t}
  printf '"%s"' "$s"
}

set_status() {
  local f="$dir/sessions/$pid.json"
  printf '{"pid":%d,"sessionId":"%s","cwd":%s,"procStart":"%s","pidDomain":"%s","kind":"interactive","status":"%s"}\n' \
    "$pid" "$sid" "$(json_str "$PWD")" "$proc_start" "$domain" "$1" >"$f.tmp"
  mv "$f.tmp" "$f"
}

# The time now, to the millisecond. Cut from all nine digits: the date of
# uutils (Ubuntu 26.04) drops the leading zeros of %3N, so .070 became .709.
utc_ms() {
  local t
  t=$(date -u +%Y-%m-%dT%H:%M:%S.%N)
  printf '%sZ' "${t:0:23}"
}

# Row ids go on after the rows a resumed transcript has
seq_n=0
[ -f "$journal" ] && seq_n=$(wc -l <"$journal")
entry() { # type, content JSON[, more fields of the row: ,"toolUseResult":{...}]
  seq_n=$((seq_n + 1))
  printf '{"type":"%s","uuid":"%s-%04d","timestamp":"%s","cwd":%s,"message":{"role":"%s","content":%s}%s}\n' \
    "$1" "${sid:0:31}" "$seq_n" "$(utc_ms)" "$(json_str "$PWD")" "$1" "$2" "${3:-}" >>"$journal"
}
# slow_turn works for $1 seconds, reading the keys meanwhile: false as soon
# as an Escape comes (the turn interrupted), the others dropped.
slow_turn() {
  local end key
  end=$(($(date +%s%N) + ${1%.*} * 1000000000))
  while [ "$(date +%s%N)" -lt "$end" ]; do
    if IFS= read -rsn1 -t $wait_key key && [ "$key" = $'\e' ]; then
      # Alone, not the start of an arrow key's sequence
      if ! IFS= read -rsn1 -t $wait_esc key; then return 1; fi
    fi
  done
  return 0
}

say() { entry assistant "[{\"type\":\"text\",\"text\":$(json_str "$1")}]"; }

# A reply whose two blocks repeat one message's id, model and usage, as
# Claude Code writes every block of a message.
say_usage() {
  local id now usage block
  id="msg_e2e_$(date +%s%N)"
  now=$(utc_ms)
  usage='{"input_tokens":1000,"cache_read_input_tokens":200000,"cache_creation_input_tokens":5000,"cache_creation":{"ephemeral_5m_input_tokens":5000,"ephemeral_1h_input_tokens":0},"output_tokens":2000}'
  for block in 'Counting tokens.' 'Counted.'; do
    seq_n=$((seq_n + 1))
    printf '{"type":"assistant","uuid":"%s-%04d","timestamp":"%s","cwd":%s,"message":{"id":"%s","model":"claude-sonnet-5-5","role":"assistant","content":[{"type":"text","text":%s}],"usage":%s}}\n' \
      "${sid:0:31}" "$seq_n" "$now" "$(json_str "$PWD")" "$id" "$(json_str "$block")" "$usage" >>"$journal"
  done
}

# A tool call on a file of the directory and its result; err makes the
# result an error.
tool_call() { # id, tool, file, err
  local path
  path=$(json_str "$PWD/$3")
  entry assistant "[{\"type\":\"tool_use\",\"id\":\"$1\",\"name\":\"$2\",\"input\":{\"file_path\":$path}}]"
  if [ -n "${4:-}" ]; then
    entry user "[{\"type\":\"tool_result\",\"tool_use_id\":\"$1\",\"content\":\"String to replace not found\",\"is_error\":true}]"
  else
    entry user "[{\"type\":\"tool_result\",\"tool_use_id\":\"$1\",\"content\":\"ok\"}]"
  fi
}

# What "touch files" does: the files really change, as the calls say.
touch_files() {
  # Unique in the transcript on any date(1): the row count goes on
  local n="${seq_n}_$$"
  echo "edited by the agent" >>touched-edit.txt
  tool_call "toolu_edit_$n" Edit touched-edit.txt
  echo "written by the agent" >touched-new.txt
  tool_call "toolu_write_$n" Write touched-new.txt
  tool_call "toolu_fail_$n" Edit touched-failed.txt err
}

# Two background subagents as Claude Code keeps them, beside the transcript:
# e2esub1 ends (the queue-operation row Claude Code writes when one does),
# e2esub2 keeps running with its last tool a Grep.
subagents() {
  local subs="$project/$sid/subagents" now id
  now=$(utc_ms)
  mkdir -p "$subs"
  for id in e2esub1 e2esub2; do
    printf '{"agentType":"code-reviewer","description":"Review %s","toolUseId":"toolu_%s","spawnDepth":1,"requestShape":"background"}\n' \
      "$id" "$id" >"$subs/agent-$id.meta.json"
    printf '{"isSidechain":true,"agentId":"%s","type":"user","timestamp":"%s","message":{"role":"user","content":"Review it"}}\n' \
      "$id" "$now" >"$subs/agent-$id.jsonl"
    printf '{"isSidechain":true,"agentId":"%s","type":"assistant","timestamp":"%s","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_g_%s","name":"Grep","input":{"pattern":"x"}}]}}\n' \
      "$id" "$now" "$id" >>"$subs/agent-$id.jsonl"
  done
  printf '{"type":"queue-operation","operation":"enqueue","timestamp":"%s","sessionId":"%s","content":"<task-notification>\\n<task-id>e2esub1</task-id>\\n<status>completed</status>\\n</task-notification>"}\n' \
    "$now" "$sid" >>"$journal"
}

# A conversation to show before anything is sent; a resumed one has its own.
if [ -z "$resume" ] && [ ! -s "$journal" ]; then
  entry user "$(json_str 'Fix the build please')"
  entry assistant '[{"type":"text","text":"Running the tests."},{"type":"tool_use","id":"toolu_seed","name":"Bash","input":{"command":"npm test","description":"run tests"}}]'
  entry user '[{"type":"tool_result","tool_use_id":"toolu_seed","content":"1 passed"}]'
  say $'The build is **fixed**:\n\n- `npm test` passes'
  say $'How it runs:\n\n```mermaid\nflowchart LR\n  A[Test] --> B[Build]\n```\n\n```sh\nnpm test\n```'
fi

# Drawing. Rules in the recordings are 100 columns; they are cut or extended
# to the pane's width so a narrower pane does not wrap them.
cols=80
rows=24
rule() { # character, colour prefix
  local line="" i
  for ((i = 0; i < cols; i++)); do line+=$1; done
  printf '%s%s' "$2" "$line"
}
unstyled() { # sets the caller's plain to $1 without its escapes
  plain=$1
  while [[ $plain =~ ^(.*)$'\e'\[[0-9\;]*m(.*)$ ]]; do
    plain=${BASH_REMATCH[1]}${BASH_REMATCH[2]}
  done
}
fit() { # stdin: recorded lines → lines with every rule fitted to the width
  local l plain
  while IFS= read -r l || [ -n "$l" ]; do
    # Only a row that is a rule and nothing else: a box drawn beside text
    # (the preview of an option) keeps its width. Escapes are dropped in
    # bash, not with a process per row: every draw goes through here.
    unstyled "$l"
    case $l in
      *────────*) [ -z "${plain//[─ ]/}" ] && printf '%s\n' "${l%%─*}$(rule ─ '')${l##*─}" || printf '%s\n' "$l" ;;
      *╌╌╌╌╌╌╌╌*) [ -z "${plain//[╌ ]/}" ] && printf '%s\n' "${l%%╌*}$(rule ╌ '')${l##*╌}" || printf '%s\n' "$l" ;;
      *) printf '%s\n' "$l" ;;
    esac
  done
}
wrap() { # stdin: a dialog's lines → those wider than the pane wrapped at a space
  # Claude Code wraps its own rows and keeps their indent (a label's text
  # stays right of its number); left to the terminal they would go on at
  # column 0. A box drawn beside text keeps its row.
  local l plain indent rest out n word gap
  while IFS= read -r l || [ -n "$l" ]; do
    plain=""
    [ ${#l} -le "$cols" ] || unstyled "$l"
    if [ ${#plain} -le "$cols" ] || [[ $plain == *[│┌└├]* ]]; then
      printf '%s\n' "$l"
      continue
    fi
    [[ $plain =~ ^\ *(❯\ )?([0-9]+\.\ )? ]]
    printf -v indent '%*s' ${#BASH_REMATCH[0]} ''
    rest=$l out="" n=0
    while [[ $rest =~ ^(\ *)([^\ ]+)(.*)$ ]]; do
      gap=${BASH_REMATCH[1]} word=${BASH_REMATCH[2]} rest=${BASH_REMATCH[3]}
      unstyled "$word"
      if [ $((n + ${#gap} + ${#plain})) -gt "$cols" ] && [ $n -gt ${#indent} ]; then
        out+=$'\n'$indent gap="" n=${#indent}
      fi
      out+=$gap
      n=$((n + ${#gap}))
      # A word wider than a row of its own is cut where the row ends.
      while [ $((n + ${#plain})) -gt "$cols" ] && [[ $word =~ ^(($'\e'\[[0-9\;]*m)*[^$'\e'])(.*)$ ]]; do
        [ $n -lt "$cols" ] || { out+=$'\n'$indent && n=${#indent}; }
        out+=${BASH_REMATCH[1]} word=${BASH_REMATCH[3]} plain=${plain:1}
        n=$((n + 1))
      done
      out+=$word
      n=$((n + ${#plain}))
    done
    printf '%s\n' "$out"
  done
}

# A dialog recording without its trailing blank rows, which would push the
# dialog's top edge off a short pane.
dialog() {
  fit <"$screens/$1" | wrap | awk 'NF { for (; n; n--) print ""; print; next } { n++ }'
}

idle_screen="$screens/2.1.286-idle-after-turn.txt"
state=idle # idle | permission | toppings | size | drink | submit | mixed | multi | multi_milk | after_multi | partial | layout | layout_row | color | color_free
draft=""
images=()  # paths behind the draft's "[Image #N]" tokens
n_image=0  # Claude Code never restarts the number
pasted=""  # a bracketed paste, until its end
typed="" # pasted into the free-text option of "color"

draw() {
  printf '\e[H\e[2J\e[3J'
  case $state in
    idle)
      # Everything above the box, the box with the draft, the status rows.
      local top
      top=$(grep -n '^.*────────' "$idle_screen" | head -1 | cut -d: -f1)
      head -n $((top - 1)) "$idle_screen" | tail -n $((rows - 9)) | fit
      rule ─ $'\e[38;5;244m'
      printf '\n\e[39m❯ '
      local first=1 l
      while IFS= read -r l || [ -n "$l" ]; do
        [ $first = 1 ] || printf '\n  '
        printf '%s' "$l"
        first=0
      done <<<"$draft"
      printf '\n'
      rule ─ $'\e[38;5;244m'
      printf '\n'
      tail -n 4 "$idle_screen"
      ;;
    permission) dialog 2.1.286-permission-bash.txt ;;
    toppings) dialog 2.1.286-ask-multi.txt ;;
    size) dialog 2.1.286-ask-wizard.txt ;;
    drink) dialog 2.1.286-ask-wizard-tab2.txt ;;
    submit) dialog 2.1.286-ask-wizard-submit.txt ;;
    mixed) dialog 2.1.286-ask-wizard-mixed.txt ;;
    multi) dialog 2.1.286-ask-wizard-multi-open.txt ;;
    multi_milk) dialog 2.1.286-ask-wizard-multi-toggled.txt ;;
    after_multi) dialog 2.1.286-ask-wizard-after-multi.txt ;;
    partial) dialog 2.1.286-ask-wizard-submit-partial.txt ;;
    layout) dialog 2.1.286-ask-preview.txt ;;
    layout_row) dialog 2.1.286-ask-preview-pointer-2.txt ;;
    color) dialog 2.1.286-ask-free-open.txt ;;
    color_free)
      # The pointer on the free-text option: the faint placeholder, or the
      # text pasted, drawn as Claude Code draws typed text.
      local out
      out=$(dialog 2.1.286-ask-free-pointer.txt)
      [ -z "$typed" ] || out=${out//$'\e[2m\e[39mType something.\e[0m'/$'\e[39m'"$typed"}
      printf '%s\n' "$out"
      ;;
  esac
}

size() {
  local s
  s=$(stty size 2>/dev/null) || return
  rows=${s% *}
  cols=${s#* }
}

submit() {
  local text=$draft n=${#images[@]} content p data
  local paths=("${images[@]}")
  draft=""
  images=()
  [ -n "${text//[[:space:]]/}" ] || { draw; return; }
  if [ "$text" = /exit ]; then
    leaving=1
    rm -f "$dir/sessions/$pid.json"
    sleep "${FAKE_CLAUDE_EXIT_DELAY:-0}"
    exit 0
  fi
  if [ "$n" -gt 0 ]; then
    content="[{\"type\":\"text\",\"text\":$(json_str "$text")}"
    for ((p = 0; p < n; p++)); do
      # The file's bytes, as Claude Code stores a pasted image (none if gone)
      data=$(base64 -w0 <"${paths[p]}" 2>/dev/null) || data=""
      content+=",{\"type\":\"image\",\"source\":{\"type\":\"base64\",\"media_type\":\"image/png\",\"data\":\"$data\"}}"
    done
    entry user "$content]"
  else
    entry user "$(json_str "$text")"
  fi
  set_status busy
  draw
  sleep 0.3
  case $text in
    *permission*)
      if [[ $text == *steps* ]]; then
        local k p="${seq_n}_$$"
        for k in 1 2; do
          entry assistant "[{\"type\":\"tool_use\",\"id\":\"toolu_p${k}_$p\",\"name\":\"Bash\",\"input\":{\"command\":\"check-$k\"}}]"
          entry user "[{\"type\":\"tool_result\",\"tool_use_id\":\"toolu_p${k}_$p\",\"content\":\"check-$k done\"}]"
        done
      fi
      entry assistant '[{"type":"tool_use","id":"toolu_touch","name":"Bash","input":{"command":"touch scratch-one.txt","description":"Create a file named scratch-one.txt"}}]'
      state=permission
      set_status waiting
      ;;
    *toppings*)
      state=toppings
      set_status waiting
      ;;
    *order*)
      state=size
      set_status waiting
      ;;
    *extras*)
      state=mixed
      set_status waiting
      ;;
    *layout*)
      state=layout
      set_status waiting
      ;;
    *color*)
      state=color
      typed=""
      set_status waiting
      ;;
    *slow*)
      # The recorded working line over the box, as a thinking turn draws it
      printf '\e[H\e[2J\e[3J'
      dialog 2.1.312-working-thinking.txt
      if slow_turn "${FAKE_CLAUDE_SLOW:-5}"; then
        say 'Done thinking.'
      else
        # Esc ends the turn, as Claude Code records it
        entry user '[{"type":"text","text":"[Request interrupted by user]"}]'
      fi
      set_status idle
      ;;
    *writing*)
      # A reply drawn row by row over the recorded working line, as Claude
      # Code streams one, FAKE_CLAUDE_WRITE_STEP seconds apart (default
      # 1.5); the transcript gets it once it is whole
      local rows_w=("I'll read the failing test first, then the helper" "it calls, so the fix lands in the right place." "" "Two things stand out:" "- the mock never resets between runs")
      local k j
      for k in 1 2 3 4 5; do
        printf '\e[H\e[2J\e[3J'
        {
          printf '● %s\n' "${rows_w[0]}"
          for ((j = 1; j < k; j++)); do printf '  %s\n' "${rows_w[j]}"; done
          printf '\n'
          sed -n '/Incubating/,$p' "$screens/2.1.312-working-thinking.txt"
        } | fit
        sleep "${FAKE_CLAUDE_WRITE_STEP:-1.5}"
      done
      say "I'll read the failing test first, then the helper it calls, so the fix lands in the right place.

Two things stand out:

- the mock never resets between runs"
      set_status idle
      ;;
    *work*)
      printf '\e[H\e[2J\e[3J'
      dialog 2.1.312-working-thinking.txt
      local i w="${seq_n}_$$"
      for i in 1 2 3 4; do
        entry assistant "[{\"type\":\"tool_use\",\"id\":\"toolu_w${i}_$w\",\"name\":\"Bash\",\"input\":{\"command\":\"step-$i\"}}]"
        sleep "${FAKE_CLAUDE_WORK_STEP:-2}"
        if [ "$i" = 3 ]; then
          entry user "[{\"type\":\"tool_result\",\"tool_use_id\":\"toolu_w${i}_$w\",\"content\":\"step-$i: not found\",\"is_error\":true}]"
        else
          entry user "[{\"type\":\"tool_result\",\"tool_use_id\":\"toolu_w${i}_$w\",\"content\":\"step-$i done\"}]"
        fi
      done
      say 'Worked through four steps.'
      set_status idle
      ;;
    *background*)
      # A command left running in the background (three with "three" in the
      # message): the turn ends while they run, the screen's line saying so
      # (the recorded one, its count changed to three for three)
      local b="${seq_n}_$$" cmds=("pnpm test:integration") descs=("Run the integration suite") i
      [[ $text == *three* ]] && cmds+=("pnpm build --watch" "tail -f server.log") &&
        descs+=("Rebuild on change" "Follow the server log")
      for i in "${!cmds[@]}"; do
        entry assistant "[{\"type\":\"tool_use\",\"id\":\"toolu_bg_${b}_$i\",\"name\":\"Bash\",\"input\":{\"command\":\"${cmds[$i]}\",\"description\":\"${descs[$i]}\",\"run_in_background\":true}}]"
        entry user "[{\"type\":\"tool_result\",\"tool_use_id\":\"toolu_bg_${b}_$i\",\"content\":\"Command running in background with ID: bg${b}_$i\"}]" \
          ",\"toolUseResult\":{\"stdout\":\"\",\"stderr\":\"\",\"backgroundTaskId\":\"bg${b}_$i\"}"
      done
      idle_screen="$screens/2.1.332-done-background-suggestion.txt"
      if [ ${#cmds[@]} -gt 1 ]; then
        say "Three commands are still running. I'll wait for their notifications before going further."
        sed 's/1 shell still running/3 shells still running/; s/· 1 shell$/· 3 shells/' "$idle_screen" >"$dir/background-screen.txt"
        idle_screen="$dir/background-screen.txt"
      else
        say "The integration suite is still running. I'll wait for its notification before going further."
      fi
      set_status idle
      ;;
    *touch\ files*)
      touch_files
      say 'Changed two files.'
      set_status idle
      ;;
    *usage*)
      say_usage
      set_status idle
      ;;
    *questions*)
      entry assistant '[{"type":"tool_use","id":"toolu_q","name":"Bash","input":{"command":"echo one\necho two\necho three\necho four\necho hidden-five","description":"Print five lines"}}]'
      entry user '[{"type":"tool_result","tool_use_id":"toolu_q","content":"one"}]'
      say $'Before I go on:\n\n1. Which port should it listen on?\n2. Which user runs it?'
      say 'Should the logs be kept?'
      set_status idle
      ;;
    *subagents*)
      subagents
      say 'Two reviewers started; one is done.'
      set_status idle
      ;;
    *)
      if [ "$n" -gt 0 ]; then say "You said: $text (images: $n)"; else say "You said: $text"; fi
      set_status idle
      ;;
  esac
  draw
}

# The end of a paste into the input box: a path to an image file, alone,
# becomes the agent's token (server/testdata/claude/screens/2.1.288-image-*).
paste_done() {
  local p=${pasted#\"}
  p=${p%\"}
  if [[ $p =~ ^/.*\.(png|jpg|gif|webp)$ ]] && [ -f "$p" ]; then
    images+=("$p")
    n_image=$((n_image + 1))
    [ -z "$draft" ] || draft+=" "
    draft+="[Image #$n_image]"
  else
    draft+=$pasted
  fi
  pasted=""
}

answer() { # key
  case $state:$1 in
    permission:1 | permission:2)
      entry user '[{"type":"tool_result","tool_use_id":"toolu_touch","content":""}]'
      say 'Created scratch-one.txt.'
      ;;
    permission:3 | permission:esc)
      entry user '[{"type":"tool_result","tool_use_id":"toolu_touch","content":"The user doesn'"'"'t want to proceed with this tool use.","is_error":true}]'
      ;;
    size:1 | size:2) state=drink && draw && return ;;
    drink:1 | drink:2) state=submit && draw && return ;;
    submit:1) say 'Ordered: a small coffee.' ;;
    mixed:right | multi_milk:left) state=multi && draw && return ;;
    multi:left) state=mixed && draw && return ;;
    multi:2) state=multi_milk && draw && return ;;
    multi_milk:right) state=after_multi && draw && return ;;
    after_multi:right) state=partial && draw && return ;;
    partial:1) say 'Ordered extras: milk.' ;;
    layout:2) state=layout_row && draw && return ;;
    layout:1) state=layout && return ;;
    layout:$'\r' | layout:$'\n') say 'Layout: Stacked.' ;;
    layout_row:$'\r' | layout_row:$'\n') say 'Layout: Row.' ;;
    layout:esc | layout_row:esc) ;;
    color:4) state=color_free && draw && return ;;
    color:1) say 'Theme: Red.' ;;
    color_free:$'\r' | color_free:$'\n')
      [ -n "$typed" ] || return
      say "Theme: $typed."
      ;;
    color:esc | color_free:esc) ;;
    toppings:esc | size:esc | drink:esc | submit:esc | submit:2) ;;
    mixed:esc | multi:esc | multi_milk:esc | after_multi:esc | partial:esc | partial:2) ;;
    *) return ;;
  esac
  state=idle
  set_status idle
  draw
}

leaving=""
restore() {
  printf '\e[?2004l'
  stty sane 2>/dev/null
  # A session that ended with /exit is not written again
  [ -n "$leaving" ] || set_status idle
}
trap restore EXIT
trap 'exit 0' TERM HUP
# Ctrl+C clears the input box, as in the agent: the pane's tty keeps isig
# (read -s restores it), so it arrives as SIGINT and ends the read below.
interrupted=0
trap 'interrupted=1' INT

# Keys one at a time, Enter as CR, output processing kept (LF → CRLF).
stty -icanon -echo -icrnl -isig -ixon min 1
printf '\e[?2004h' # bracketed paste, so a paste is told from typing
sleep "${FAKE_CLAUDE_REGISTER_DELAY:-0}"
set_status idle
[ -n "${FAKE_CLAUDE_TITLE:-}" ] && printf '\e]0;%s\a' "$FAKE_CLAUDE_TITLE"
size
draw
if [ -n "$prompt" ]; then
  draft=$prompt
  submit
fi

pasting=0
while :; do
  if ! IFS= read -r -s -n1 -d '' -t $wait_idle ch; then
    if [ $interrupted = 1 ]; then
      interrupted=0
      [ $state != idle ] || { draft="" && images=() && draw; }
      continue
    fi
    # No key: redraw when the pane was resized.
    old="$rows $cols"
    size
    [ "$old" = "$rows $cols" ] || draw
    continue
  fi
  if [ "$ch" = $'\e' ]; then
    seq=""
    # A key's sequence, or a paste's marker, comes in one write: bytes
    # already there are read with no timeout, which a loaded machine can
    # run past before the read even starts (a paste then lost its marker
    # into the message). The wait is for an Esc alone.
    while { read -t 0 && IFS= read -r -s -n1 -d '' c; } ||
      IFS= read -r -s -n1 -d '' -t $wait_esc c; do
      seq+=$c
      case $c in [~A-Za-z]) break ;; esac
    done
    case $seq in
      '[200~') pasting=1 ;;
      '[201~') pasting=0 && { [ $state != idle ] || paste_done; } && draw ;;
      '') [ $state = idle ] || answer esc ;;
      '[C' | OC) [ $state = idle ] || answer right ;;
      '[D' | OD) [ $state = idle ] || answer left ;;
    esac
    continue
  fi
  if [ $pasting = 1 ]; then
    case $state:$ch in
      idle:$'\r' | idle:$'\n') pasted+=$'\n' ;;
      idle:*) pasted+=$ch ;;
      color_free:*) typed+=$ch ;;
    esac
    continue
  fi
  case $state:$ch in
    idle:$'\r' | idle:$'\n') submit ;;
    idle:$'\x7f') draft=${draft%?} && draw ;;
    idle:$'\x03') draft="" && images=() && draw ;; # the same key as a byte, if it ever arrives as one
    idle:*) draft+=$ch && draw ;;
    *) answer "$ch" ;;
  esac
done
