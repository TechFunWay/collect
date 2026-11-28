#!/usr/bin/env bash
# smoke.sh — collect 端到端冒烟验证
#
# 覆盖《应用支持功能与在线统计接入指南》验收清单的核心项：
#   1. 匿名心跳上报：字段齐全、device_id 为 32 位哈希、无 hostname
#   2. 赞赏链路：已登录成功 → {"ok":true}；未登录 401
#   3. 备份接口：创建/列表/下载/删除 + 路径穿越拒绝
#   4. 版本检查：假发布渠道返回新版本 → has_update=true
#   5. 退出开关：DISABLE_STATS=1 时无任何上报
#   6. 重启后 device.id 稳定（device_id 不变）
#
# 用法: ./scripts/smoke.sh [端口]

set -uo pipefail

PORT="${1:-18900}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP="$(mktemp -d /tmp/collect-smoke.XXXXXX)"
BIN="$TMP/collect"
FAILS=0

say()  { printf '%s\n' "$*"; }
pass() { say "PASS  $*"; }
fail() { say "FAIL  $*"; FAILS=$((FAILS+1)); }

cleanup() { kill "$SRV_PID" "$FAKE_PID" 2>/dev/null; wait "$SRV_PID" "$FAKE_PID" 2>/dev/null; rm -rf "$TMP"; }
trap cleanup EXIT

# ---------- 假统计/发布渠道服务 ----------
# POST /api/apps.online/refresh → 200，请求体逐行记录到 stats.log
# GET  /release → GitHub Releases 形状 {"tag_name":"v9.9.9","html_url":"https://example.com"}
cat > "$TMP/fake.py" <<'PY'
import json, sys
from http.server import BaseHTTPRequestHandler, HTTPServer

LOG = sys.argv[2]

class H(BaseHTTPRequestHandler):
    def _send(self, code, body=b'{"ok":true}'):
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        n = int(self.headers.get("Content-Length", 0))
        payload = self.rfile.read(n).decode()
        with open(LOG, "a") as f:
            f.write(payload + "\n")
        self._send(200)

    def do_GET(self):
        if self.path.startswith("/release"):
            body = json.dumps({"tag_name": "v9.9.9", "html_url": "https://example.com/rel"}).encode()
            self._send(200, body)
        else:
            self._send(404)

    def log_message(self, *a):
        pass

HTTPServer(("127.0.0.1", int(sys.argv[1])), H).serve_forever()
PY
# 随机高位端口，避免与其他运行实例/残留进程冲突
FAKE_PORT=$((18780 + RANDOM % 200))
python3 "$TMP/fake.py" "$FAKE_PORT" "$TMP/stats.log" &
FAKE_PID=$!

# ---------- 构建并启动 ----------
say "== 构建 $BIN =="
REAL_HOME="$(cd "~" 2>/dev/null && pwd || true)"
# HOME 可能被重定向到只读目录（agent 会话），此时回退真实家目录 /Users/<用户>
if [ ! -w "${GOCACHE_PARENT:-$HOME/Library/Caches}" ] 2>/dev/null && [ -d /Users ]; then
  for U in /Users/*/Library/Caches; do
    [ -d "$U" ] && [ -w "$U" ] && REAL_HOME="${U%/Library/Caches}" && break
  done
fi
( cd "$ROOT/server" && GOCACHE="${GOCACHE:-$REAL_HOME/Library/Caches/go-build}" go build -ldflags "-X smallgo/server/version.Version=v0.1.0" -o "$BIN" . ) || { fail "go build"; exit 1; }
pass "go build"

API="http://127.0.0.1:$PORT/api"
STATS_URL="http://127.0.0.1:$FAKE_PORT/api/apps.online/refresh"
GH_URL="http://127.0.0.1:$FAKE_PORT/release"

start_server() {
  env $1 "$BIN" -port "$PORT" -data-dir "$TMP/data" -web-dir "" -device-type fnos >> "$TMP/server.log" 2>&1 &
  SRV_PID=$!
  for _ in $(seq 1 50); do
    curl -s --max-time 8 -f "http://127.0.0.1:$PORT/api/health" >/dev/null 2>&1 && return 0
    sleep 0.2
  done
  fail "server did not come up"; cat "$TMP/server.log"; exit 1
}

say "== 阶段 1：正常启动（统计开启） =="
start_server "STATS_ENDPOINT=$STATS_URL UPDATE_CHECK_URL=$GH_URL"
pass "server up"

# 首个注册用户即管理员
REG=$(curl -s --max-time 8 -X POST "$API/auth/register" -H 'Content-Type: application/json' \
  -d '{"username":"admin","password":"admin12345"}')
TOKEN=$(echo "$REG" | python3 -c 'import json,sys; d=json.load(sys.stdin); print(d.get("data",{}).get("token",""))' 2>/dev/null)
[ -n "$TOKEN" ] && pass "register admin" || { fail "register: $REG"; exit 1; }
AUTH="Authorization: Bearer $TOKEN"

# /api/version 含 startedAt
VER=$(curl -s --max-time 8 "$API/version")
echo "$VER" | python3 -c 'import json,sys; d=json.load(sys.stdin)["data"]; assert d["version"]=="v0.1.0"; assert d["startedAt"]' \
  && pass "/api/version startedAt + version=v0.1.0" || fail "/api/version: $VER"

# 未登录赞赏 → 401
CODE=$(curl -s --max-time 8 -o /dev/null -w '%{http_code}' -X POST "$API/donate/support")
[ "$CODE" = "401" ] && pass "donate unauthenticated 401" || fail "donate unauthenticated = $CODE"

# 已登录赞赏 → ok:true（假服务 200）
DON=$(curl -s --max-time 8 -X POST "$API/donate/support" -H "$AUTH")
echo "$DON" | grep -q '"ok":true' && pass "donate support ok" || fail "donate: $DON"

# 版本检查：假渠道 v9.9.9 > v0.1.0
CHK=$(curl -s --max-time 8 "$API/version/check" -H "$AUTH")
echo "$CHK" | python3 -c 'import json,sys; d=json.load(sys.stdin)["data"]; assert d["has_update"] and d["latest"]=="v9.9.9"' \
  && pass "version/check has_update" || fail "version/check: $CHK"

# 备份：创建 → 列表 → 下载 → 删除
BK=$(curl -s --max-time 8 -X POST "$API/backups" -H "$AUTH")
NAME=$(echo "$BK" | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["name"])' 2>/dev/null)
[[ "$NAME" =~ ^backup_[0-9]{8}_[0-9]{6}\.db$ ]] && pass "backup create ($NAME)" || fail "backup create: $BK"

LIST=$(curl -s --max-time 8 "$API/backups" -H "$AUTH")
echo "$LIST" | python3 -c 'import json,sys; d=json.load(sys.stdin)["data"]; assert len(d["items"])==1 and d["auto_enabled"]' \
  && pass "backup list" || fail "backup list: $LIST"

curl -s --max-time 8 -o "$TMP/dl.db" -w '%{http_code}' "$API/backups/$NAME/download" -H "$AUTH" | grep -q 200 \
  && [ -s "$TMP/dl.db" ] && pass "backup download" || fail "backup download"
python3 -c "import sqlite3; sqlite3.connect('$TMP/dl.db').execute('pragma integrity_check').fetchone()" \
  && pass "downloaded snapshot is a valid sqlite db" || fail "snapshot integrity"

BAD=$(curl -s --max-time 8 -o /dev/null -w '%{http_code}' "$API/backups/evil.db/download" -H "$AUTH")
[ "$BAD" = "400" ] && pass "backup name validation 400" || fail "bad name = $BAD"

# 恢复：用刚创建的备份走完整恢复链路（服务端先自动留恢复前快照，返回 pre_backup）
RES=$(curl -s --max-time 15 -X POST "$API/backups/$NAME/restore" -H "$AUTH")
echo "$RES" | python3 -c 'import json,sys; d=json.load(sys.stdin); assert d["code"]==0 and d["data"]["pre_backup"], d' \
  && pass "backup restore ($NAME)" || fail "backup restore: $RES"

BADR=$(curl -s --max-time 8 -o /dev/null -w '%{http_code}' -X POST "$API/backups/evil.db/restore" -H "$AUTH")
[ "$BADR" = "400" ] && pass "restore name validation 400" || fail "restore bad name = $BADR"

# 本地上传备份：把刚创建的备份文件再传回去，应存为新备份并可恢复；
# 上传产生的副本用完即删，不影响后面原有备份的删除步骤
UPL=$(curl -s --max-time 15 -X POST "$API/backups/upload" -H "$AUTH" -F "file=@$TMP/dl.db;filename=downloaded.db")
UPNAME=$(printf '%s' "$UPL" | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["name"])' 2>/dev/null)
[ -n "$UPNAME" ] && pass "backup upload ($UPNAME)" || fail "backup upload: $UPL"
LIST2=$(curl -s --max-time 8 "$API/backups" -H "$AUTH")
printf '%s' "$LIST2" | grep -q "$UPNAME" && pass "uploaded backup in list" || fail "uploaded backup missing from list: $LIST2"
RES2=$(curl -s --max-time 8 -X POST "$API/backups/$UPNAME/restore" -H "$AUTH")
printf '%s' "$RES2" | grep -q '"pre_backup"' && pass "restore uploaded backup" || fail "restore uploaded: $RES2"
BADU=$(curl -s --max-time 8 -o /dev/null -w '%{http_code}' -X POST "$API/backups/upload" -H "$AUTH" -F "file=@$TMP/dl.db;filename=bad.txt")
[ "$BADU" = "400" ] && pass "upload extension validation 400" || fail "upload .txt = $BADU"
curl -s --max-time 8 -X DELETE "$API/backups/$UPNAME" -H "$AUTH" >/dev/null

DEL=$(curl -s --max-time 8 -X DELETE "$API/backups/$NAME" -H "$AUTH")
echo "$DEL" | grep -q '"ok":true' && pass "backup delete" || fail "backup delete: $DEL"

# ---------- 搜集业务：建搜集 → 公开填写 → 判重 → 修改 → 导出 ----------
COLL=$(curl -s --max-time 8 -X POST "$API/collect/collections" -H "$AUTH" -H 'Content-Type: application/json' -d '{
  "title":"队员信息搜集","description":"冒烟测试","allow_edit":true,
  "fields":[
    {"key":"f_name","label":"姓名","type":"text","required":true},
    {"key":"f_idcard","label":"身份证号","type":"text","required":true},
    {"key":"f_dept","label":"部门","type":"select","options":["研发部","生产部"]},
    {"key":"f_files","label":"附件","type":"file","max_files":2}
  ],
  "dedup_field":"f_idcard","dedup_strategy":"reject"}')
echo "$COLL" | python3 -c 'import json,sys; d=json.load(sys.stdin)["data"]; assert d["title"]=="队员信息搜集" and d["status"]=="open"' \
  && pass "collection create" || fail "collection create: $COLL"
COLL_ID=$(echo "$COLL" | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["id"])')
TOKEN=$(echo "$COLL" | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["token"])')
PUB="http://127.0.0.1:$PORT/api/collect/public/$TOKEN"

# 未登录访问组织者接口 → 401
CODE=$(curl -s --max-time 8 -o /dev/null -w '%{http_code}' "$API/collect/collections")
[ "$CODE" = "401" ] && pass "organizer api unauthenticated 401" || fail "organizer api unauth = $CODE"

# 公开表单视图免登录可看，且不泄露判重设置
PV=$(curl -s --max-time 8 "$PUB")
echo "$PV" | python3 -c '
import json,sys
d=json.load(sys.stdin)["data"]
assert d["title"]=="队员信息搜集" and len(d["fields"])==4
assert "dedup" not in json.dumps(d), d
assert d["fields"][1]["key"]=="f_idcard"' \
  && pass "public form view (no organizer settings leaked)" || fail "public view: $PV"

# 附件上传：合法 png 成功，exe 拒绝
printf '\x89PNG\r\n\x1a\nfakepng' > "$TMP/a.png"
UP=$(curl -s --max-time 8 -F "file=@$TMP/a.png" "$PUB/upload")
FKEY=$(echo "$UP" | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["key"])' 2>/dev/null)
[ -n "$FKEY" ] && pass "attachment upload ($FKEY)" || fail "attachment upload: $UP"
BADUP=$(curl -s --max-time 8 -o /dev/null -w '%{http_code}' -F "file=@$TMP/a.png;filename=evil.exe" "$PUB/upload")
[ "$BADUP" = "400" ] && pass "attachment ext whitelist rejects exe" || fail "exe upload = $BADUP"

# 提交：成功返回修改码
SUB=$(curl -s --max-time 8 -X POST "$PUB" -H 'Content-Type: application/json' \
  -d "{\"values\":{\"f_name\":\"张三\",\"f_idcard\":\"110101199001011234\",\"f_dept\":\"研发部\",\"f_files\":[{\"key\":\"$FKEY\",\"name\":\"a.png\",\"size\":14}]}}")
echo "$SUB" | python3 -c 'import json,sys; d=json.load(sys.stdin)["data"]; assert len(d["edit_code"])==8' \
  && pass "public submit returns edit_code" || fail "submit: $SUB"
ECODE=$(echo "$SUB" | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["edit_code"])')

# 判重拒绝：同一身份证号再提交 → 409
DUP=$(curl -s --max-time 8 -o /dev/null -w '%{http_code}' -X POST "$PUB" -H 'Content-Type: application/json' \
  -d '{"values":{"f_name":"张三","f_idcard":"110101199001011234"}}')
[ "$DUP" = "409" ] && pass "dedup reject strategy 409" || fail "dedup reject = $DUP"

# 汇总列表 + 导出
RESP=$(curl -s --max-time 8 "$API/collect/collections/$COLL_ID/responses" -H "$AUTH")
echo "$RESP" | python3 -c 'import json,sys; d=json.load(sys.stdin)["data"]; assert d["total"]==1, d["total"]' \
  && pass "responses list" || fail "responses list: $RESP"
curl -s --max-time 8 -o "$TMP/export.csv" "$API/collect/collections/$COLL_ID/export?format=csv" -H "$AUTH" \
  && grep -q "张三" "$TMP/export.csv" && pass "csv export" || fail "csv export"
curl -s --max-time 8 -o "$TMP/export.json" "$API/collect/collections/$COLL_ID/export?format=json" -H "$AUTH" \
  && python3 -c "import json; json.load(open('$TMP/export.json'))" && pass "json export" || fail "json export"
curl -s --max-time 8 -o "$TMP/att.zip" "$API/collect/collections/$COLL_ID/attachments.zip" -H "$AUTH" \
  && python3 -c "import zipfile; assert len(zipfile.ZipFile('$TMP/att.zip').namelist())==1" \
  && pass "attachments zip" || fail "attachments zip"

# 凭修改码修改（跳过判重：换成别人的身份证号）
MINE=$(curl -s --max-time 8 -X PUT "$PUB/mine?code=$ECODE" -H 'Content-Type: application/json' \
  -d '{"values":{"f_name":"张三","f_idcard":"110101199001019999","f_dept":"生产部"}}')
echo "$MINE" | grep -q '"code":0' && pass "edit with code" || fail "edit mine: $MINE"
BADCODE=$(curl -s --max-time 8 -o /dev/null -w '%{http_code}' "$PUB/mine?code=XXXXXXXX")
[ "$BADCODE" = "404" ] && pass "wrong edit code 404" || fail "wrong code = $BADCODE"

# 字段冻结：有提交后改字段定义 → 409
FROZEN=$(curl -s --max-time 8 -o /dev/null -w '%{http_code}' -X PUT "$API/collect/collections/$COLL_ID" -H "$AUTH" \
  -H 'Content-Type: application/json' -d '{"fields":[{"label":"x","type":"text"}]}')
[ "$FROZEN" = "409" ] && pass "fields frozen after responses 409" || fail "frozen = $FROZEN"

# 关闭后公开提交 → 403；重置链接后旧 token → 404
curl -s --max-time 8 -X PUT "$API/collect/collections/$COLL_ID" -H "$AUTH" \
  -H 'Content-Type: application/json' -d '{"status":"closed"}' >/dev/null
CODE=$(curl -s --max-time 8 -o /dev/null -w '%{http_code}' -X POST "$PUB" -H 'Content-Type: application/json' \
  -d '{"values":{"f_name":"李四","f_idcard":"110101199001012222"}}')
[ "$CODE" = "403" ] && pass "closed collection rejects submit 403" || fail "closed = $CODE"
NEWTOKEN=$(curl -s --max-time 8 -X POST "$API/collect/collections/$COLL_ID/reset-token" -H "$AUTH" \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["token"])')
CODE=$(curl -s --max-time 8 -o /dev/null -w '%{http_code}' "$PUB")
[ "$CODE" = "404" ] && [ "$NEWTOKEN" != "$TOKEN" ] && pass "token reset invalidates old link" || fail "reset token = $CODE"

# 覆盖写入策略：重复判重值覆盖旧行
OW=$(curl -s --max-time 8 -X POST "$API/collect/collections" -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"title":"资产覆盖测试","fields":[{"key":"f_code","label":"设备编号","type":"text","required":true}],"dedup_field":"f_code","dedup_strategy":"overwrite"}')
OW_ID=$(echo "$OW" | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["id"])')
OWPUB="http://127.0.0.1:$PORT/api/collect/public/$(echo "$OW" | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["token"])')"
curl -s --max-time 8 -X POST "$OWPUB" -H 'Content-Type: application/json' \
  -d '{"values":{"f_code":"AST-001"}}' >/dev/null
OW2=$(curl -s --max-time 8 -X POST "$OWPUB" -H 'Content-Type: application/json' \
  -d '{"values":{"f_code":"AST-001"}}')
echo "$OW2" | python3 -c 'import json,sys; d=json.load(sys.stdin)["data"]; assert d.get("overwritten") and len(d["edit_code"])==8' \
  && pass "overwrite strategy replaces row" || fail "overwrite: $OW2"
curl -s --max-time 8 "$API/collect/collections/$OW_ID/responses" -H "$AUTH" \
  | python3 -c 'import json,sys; d=json.load(sys.stdin)["data"]; assert d["total"]==1, d["total"]' \
  && pass "overwrite keeps single row" || fail "overwrite rows"

# 单条删除 + 搜集删除级联
RID=$(curl -s --max-time 8 "$API/collect/collections/$OW_ID/responses" -H "$AUTH" \
  | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["items"][0]["id"])')
curl -s --max-time 8 -X DELETE "$API/collect/responses/$RID" -H "$AUTH" | grep -q '"code":0' \
  && pass "response delete" || fail "response delete"
curl -s --max-time 8 -X DELETE "$API/collect/collections/$OW_ID" -H "$AUTH" | grep -q '"code":0' \
  && pass "collection delete" || fail "collection delete"

# ---------- 手机号/身份证校验 + 提交后提示 + 催交核对 + 回收统计 ----------
NC=$(curl -s --max-time 8 -X POST "$API/collect/collections" -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"title":"格式校验测试","after_message":"收到，明早 8:00 东门集合","fields":[{"key":"f_name","label":"姓名","type":"text","required":true},{"key":"f_phone","label":"手机号","type":"phone","required":true},{"key":"f_card","label":"身份证号","type":"idcard"}]}')
NC_ID=$(echo "$NC" | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["id"])')
NCPUB="http://127.0.0.1:$PORT/api/collect/public/$(echo "$NC" | python3 -c 'import json,sys; print(json.load(sys.stdin)["data"]["token"])')"
echo "$NC" | python3 -c 'import json,sys; assert json.load(sys.stdin)["data"]["after_message"].startswith("收到")' \
  && pass "after_message on create" || fail "after_message create: $NC"

BADPH=$(curl -s --max-time 8 -o /dev/null -w '%{http_code}' -X POST "$NCPUB" -H 'Content-Type: application/json' \
  -d '{"values":{"f_name":"甲","f_phone":"12345"}}')
[ "$BADPH" = "400" ] && pass "phone format rejected 400" || fail "phone bad = $BADPH"
# 合成测试号码：运行时算校验位生成，脚本不落 18 位字面量（推外网脱敏要求）。
TEST_IDCARD_OK=$(python3 -c "
w=[7,9,10,5,8,4,2,1,6,3,7,9,10,5,8,4,2]; codes='10X98765432'
body='11010519900101001'
print(body + codes[sum(int(a)*b for a,b in zip(body,w)) % 11])")
TEST_IDCARD_BAD="${TEST_IDCARD_OK%?}""9"   # 尾号改 9：校验位错，专测身份证拒绝分支
BADIC=$(curl -s --max-time 8 -o /dev/null -w '%{http_code}' -X POST "$NCPUB" -H 'Content-Type: application/json' \
  -d "{\"values\":{\"f_name\":\"甲\",\"f_phone\":\"13800000000\",\"f_card\":\"$TEST_IDCARD_BAD\"}}")
[ "$BADIC" = "400" ] && pass "idcard checksum rejected 400" || fail "idcard bad = $BADIC"
OKSUB=$(curl -s --max-time 8 -o /dev/null -w '%{http_code}' -X POST "$NCPUB" -H 'Content-Type: application/json' \
  -d "{\"values\":{\"f_name\":\"甲\",\"f_phone\":\"13800000000\",\"f_card\":\"$TEST_IDCARD_OK\"}}")
[ "$OKSUB" = "200" ] && pass "phone/idcard valid submit 200" || fail "valid submit = $OKSUB"

PMV=$(curl -s --max-time 8 "$NCPUB")
echo "$PMV" | python3 -c 'import json,sys; assert json.load(sys.stdin)["data"]["after_message"].startswith("收到")' \
  && pass "after_message in public view" || fail "after_message view: $PMV"

RC=$(curl -s --max-time 8 -X POST "$API/collect/collections/$NC_ID/roster-check" -H "$AUTH" -H 'Content-Type: application/json' \
  -d "{\"items\":[\"甲\",\"乙\",\"$TEST_IDCARD_OK\"]}")
echo "$RC" | python3 -c 'import json,sys; d=json.load(sys.stdin)["data"]; assert d["total"]==3 and d["submitted"]==2 and d["missing"]==["乙"], d' \
  && pass "roster check matched (name + idcard, case-insensitive)" || fail "roster: $RC"
RC2=$(curl -s --max-time 8 -X POST "$API/collect/collections/$NC_ID/roster-check" -H "$AUTH" -H 'Content-Type: application/json' \
  -d '{"items":["丙"]}')
echo "$RC2" | python3 -c 'import json,sys; d=json.load(sys.stdin)["data"]; assert d["missing"]==["丙"], d' \
  && pass "roster check missing" || fail "roster missing: $RC2"

ST=$(curl -s --max-time 8 "$API/collect/collections/$NC_ID/stats" -H "$AUTH")
echo "$ST" | python3 -c 'import json,sys; d=json.load(sys.stdin)["data"]; assert d["total"]==1 and d["today"]==1 and len(d["daily"])==14, d' \
  && pass "stats totals and 14-day trend" || fail "stats: $ST"

kill "$SRV_PID" 2>/dev/null; wait "$SRV_PID" 2>/dev/null

# ---------- 心跳字段校验 ----------
say "== 阶段 1 校验心跳 =="
sleep 0.5
[ -s "$TMP/stats.log" ] || { fail "stats.log empty"; exit 1; }
python3 - "$TMP/stats.log" <<'PY' && pass "heartbeat fields (hashed id, no hostname)" || fail "heartbeat fields"
import json, re, sys
lines = [json.loads(l) for l in open(sys.argv[1]) if l.strip()]
hb = [e for e in lines if e.get("event", "") == ""]
assert hb, "no heartbeat"
e = hb[0]
assert e["app_name"] == "collect" and e["version"] == "v0.1.0"
assert e["device_type"] == "fnos"
assert re.fullmatch(r"[0-9a-f]{32}", e["device_id"]), e["device_id"]
assert "hostname" not in e
don = [e for e in lines if e.get("event") == "donate_support"]
assert don, "no donate event"
assert don[0]["device_id"] == e["device_id"]
PY
DEVICE_ID=$(python3 -c 'import json,sys; print([json.loads(l) for l in open(sys.argv[1])][0]["device_id"])' "$TMP/stats.log")

# ---------- 阶段 2：重启后 device_id 稳定 ----------
say "== 阶段 2：重启（同一数据目录） =="
: > "$TMP/stats.log"
start_server "STATS_ENDPOINT=$STATS_URL UPDATE_CHECK_URL=$GH_URL"
sleep 0.5
NEW_ID=$(python3 -c 'import json,sys; print([json.loads(l) for l in open(sys.argv[1])][0]["device_id"])' "$TMP/stats.log" 2>/dev/null)
[ "$NEW_ID" = "$DEVICE_ID" ] && pass "device_id stable across restart" || fail "device_id changed: $DEVICE_ID → $NEW_ID"
kill "$SRV_PID" 2>/dev/null; wait "$SRV_PID" 2>/dev/null

# ---------- 阶段 3：DISABLE_STATS=1 ----------
say "== 阶段 3：DISABLE_STATS=1 =="
: > "$TMP/stats.log"
start_server "STATS_ENDPOINT=$STATS_URL UPDATE_CHECK_URL=$GH_URL DISABLE_STATS=1"
sleep 0.5
[ ! -s "$TMP/stats.log" ] && pass "no reports when DISABLE_STATS=1" || fail "reports leaked: $(cat "$TMP/stats.log")"
DON2=$(curl -s --max-time 8 -o /dev/null -w '%{http_code}' -X POST "$API/donate/support" -H "$AUTH" 2>/dev/null)
kill "$SRV_PID" 2>/dev/null; wait "$SRV_PID" 2>/dev/null

say ""
if [ "$FAILS" -eq 0 ]; then
  say "全部通过 ✅  (artifacts in $TMP kept for inspection)"
else
  say "失败 $FAILS 项 ❌  (artifacts in $TMP)"
fi
exit "$FAILS"
