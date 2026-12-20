import React, { useEffect, useState } from "react";
import {
  Package,
  CloudUpload,
  Database,
  KeyRound,
  Eye,
  EyeOff,
  ClipboardList,
  Copy,
  LogOut,
  RefreshCw,
  CheckCircle,
} from "lucide-react";
import ReleaseUpload, { platformLabel } from "./ReleaseUpload";
import type { Row } from "./main";
const sections = ["版本管理", "对象存储", "数据备份", "发布令牌", "操作日志"];
const platforms = [
  "windows-amd64",
  "linux-amd64",
  "linux-arm64",
  "darwin-amd64",
  "darwin-arm64",
  "android",
  "ios",
];
const icons = [Package, CloudUpload, Database, KeyRound, ClipboardList];
const time = (t: number) =>
  new Date(t * 1000 + 28800000).toISOString().slice(0, 16).replace("T", " ");
const arr = (s: string) =>
  s
    .split("\n")
    .map((t) => t.trim())
    .filter(Boolean);
type Storage = { Bucket: string; Region: string; Mode: string; Prefix: string };
type Plan = {
  On: boolean;
  Time: string;
  Days: number;
  Weekday: number;
  Bucket: string;
  Region: string;
};
type Snapshot = {
  ID: string;
  At: number;
  Error: string;
  Size: number;
  Hash: string;
  Auto: boolean;
};
type State = {
  Storage: Storage;
  SecretIdHint: string;
  Plan: Plan;
  URL: string;
  Enabled: boolean;
  Tokens: {
    ID: string;
    Name: string;
    Scope: string;
    Expires: number;
    Publish: boolean;
  }[];
  Jobs: {
    Released?: string[];
    ID: string;
    State: string;
    Error: string;
    Files: { Item: Row }[];
  }[];
  Backups: Snapshot[];
  Logs: { Event: string; At: number }[];
  History: Row[];
};
function next(p: Plan) {
  let d = new Date(Date.now() + 28800000);
  let [h, m] = p.Time.split(":").map(Number);
  d.setUTCHours(h, m, 0, 0);
  if (!Number.isFinite(+d)) return "请选择时间";
  if (+d <= Date.now() + 28800000) d.setUTCDate(d.getUTCDate() + 1);
  if (p.Weekday !== -1)
    d.setUTCDate(d.getUTCDate() + ((p.Weekday + 7 - d.getUTCDay()) % 7));
  return time(+d / 1000 - 28800);
}
const states: Record<string, string> = {
  draft: "草稿",
  failed: "失败",
  published: "已发布",
  uploading: "待校验",
};
export default function Admin() {
  const [s, set] = useState<State | null>(null),
    [uploading, showUpload] = useState(false),
    [transferring, transfer] = useState(false),
    [busy, wait] = useState(false),
    [note, say] = useState(""),
    [page, go] = useState(0),
    [secret, key] = useState(""),
    [pass, password] = useState(""),
    [storage, store] = useState<Storage>({} as Storage),
    [checked, verify] = useState(false),
    [cosId, setCosId] = useState(""),
    [cosKey, setCosKey] = useState(""),
    [visible, reveal] = useState(false),
    [plan, schedule] = useState<Plan>({} as Plan),
    [edit, select] = useState<Row | null>(null),
    [snap, view] = useState<Snapshot | null>(null);
  function clearCredentials() {
    setCosId("");
    setCosKey("");
    reveal(false);
    verify(false);
  }
  function changeStorage(next: Storage) {
    if (next.Mode !== storage.Mode) clearCredentials();
    store(next);
    verify(false);
    say("");
  }
  const storageInput =
    storage.Mode === "managed"
      ? { ...storage, SecretId: cosId.trim(), SecretKey: cosKey.trim() }
      : storage;
  async function request(action: string, data: unknown = {}) {
    const r = await fetch("/api/admin/" + action, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(data),
    });
    if (r.status === 401) {
      clearCredentials();
      showUpload(false);
      set(null);
      key("");
      return null;
    }
    if (!r.ok) throw Error(await r.json().catch(() => "请求失败"));
    return r.json();
  }
  async function run(act = "state", data: unknown = {}, success = "") {
    if (busy) return;
    wait(true);
    if (act === "test" || act === "enable") {
      verify(false);
      reveal(false);
    }
    say("");
    try {
      if (act !== "state") {
        const result = await request(act, data);
        if (!result) return;
        if (act === "token") key(result);
        if (act === "test") {
          verify(true);
          say("连接测试通过，请保存并启用");
          return;
        }
        if (act === "login") password("");
        if (act === "enable" || act === "logout" || act === "restore")
          clearCredentials();
        if (act === "edit") select(null);
        if (act === "restore" || act === "logout") {
          showUpload(false);
          set(null);
          key("");
          view(null);
          say(success);
          return;
        }
      }
      const v: State = await request("state");
      if (v) {
        set(v);
        store(v.Storage);
        schedule(v.Plan);
        say(success);
      }
    } catch (e) {
      say((e as Error).message);
    } finally {
      wait(false);
    }
  }
  useEffect(() => {
    run();
  }, []);
  if (!s)
    return (
      <div className="login">
        <form
          onSubmit={(e) => {
            e.preventDefault();
            run("login", { Password: pass });
          }}
        >
          <img src="/logo.png" />
          <h2>小熊清单官网后台</h2>
          <label>
            管理员密码
            <input
              type="password"
              autoComplete="current-password"
              value={pass}
              onChange={(e) => password(e.target.value)}
              required
            />
          </label>
          <button className="btn" disabled={busy || transferring}>
            登录
          </button>
          <p role="alert">{note}</p>
        </form>
      </div>
    );
  const history = s.History || [],
    records = s.Backups || [];
  return (
    <div className="admin">
      <aside>
        <a className="brand" href="/">
          <img src="/logo.png" />
          <div>
            小熊清单<small>官网后台</small>
          </div>
        </a>
        {sections.map((t, i) => {
          const I = icons[i];
          return (
            <button
              key={t}
              disabled={busy || transferring}
              className={page === i ? "selected" : ""}
              onClick={() => {
                showUpload(false);
                go(i);
                clearCredentials();
                store(s.Storage);
                say("");
                key("");
                select(null);
                view(null);
              }}
            >
              <I />
              {t}
            </button>
          );
        })}
        <button disabled={busy || transferring} onClick={() => run("logout")}>
          <LogOut />
          退出登录
        </button>
      </aside>
      <main>
        <div className="split">
          <h1>{sections[page]}</h1>
          {page === 1 ? (
            <em>
              {checked
                ? "测试通过"
                : !s.Enabled ||
                    cosId ||
                    cosKey ||
                    JSON.stringify(s.Storage) !== JSON.stringify(storage)
                  ? "待验证"
                  : "已启用"}
            </em>
          ) : page === 2 ? (
            <button
              disabled={!s.Enabled || busy}
              className="btn"
              onClick={() => run("backup", {}, "备份已完成并验证")}
            >
              <CloudUpload />
              立即备份
            </button>
          ) : (
            <button
              disabled={busy || transferring}
              aria-label="刷新"
              onClick={() => run()}
            >
              <RefreshCw />
            </button>
          )}
        </div>
        {busy && <p role="status">正在处理，请稍候…</p>}
        {note && (
          <p className="notice" role="alert">
            {note}
          </p>
        )}
        <fieldset disabled={busy || transferring}>
          {page === 0 && (
            <>
              {!uploading && (
                <div className="split">
                  <p>管理各平台版本、功能清单和发布任务。</p>
                  <button
                    className="btn"
                    disabled={!s.Enabled}
                    onClick={() => {
                      select(null);
                      say("");
                      showUpload(true);
                    }}
                  >
                    <CloudUpload />
                    上传新版本
                  </button>
                </div>
              )}
              {!s.Enabled && (
                <p className="notice">请先在「对象存储」中配置并启用存储。</p>
              )}
              {uploading && (
                <ReleaseUpload
                  request={request}
                  onBusy={transfer}
                  onSaved={() => {
                    showUpload(false);
                    run(
                      "state",
                      {},
                      "草稿已保存，请在发布任务中核对版本和功能后确认发布。",
                    );
                  }}
                  onCancel={() => showUpload(false)}
                />
              )}
              {edit && (
                <form
                  className="editor"
                  onSubmit={(e) => {
                    e.preventDefault();
                    run(
                      "edit",
                      {
                        ID: edit.ID,
                        Notes: {
                          Title: edit.Title,
                          Version: edit.Version,
                          Changes: edit.Changes,
                          Features: edit.Features,
                          Compatibility: edit.Compatibility,
                          Store: edit.Store,
                        },
                      },
                      "说明已更新",
                    );
                  }}
                >
                  <h3>
                    {edit.Platform} · v{edit.Version}
                  </h3>
                  <label>
                    标题
                    <input
                      value={edit.Title}
                      required
                      onChange={(e) =>
                        select({ ...edit, Title: e.target.value })
                      }
                    />
                  </label>
                  {(["Changes", "Features"] as const).map((f, i) => (
                    <label key={f}>
                      {i ? "完整功能清单" : "更新内容"}（每行一条）
                      <textarea
                        required
                        value={edit[f].join("\n")}
                        onChange={(e) =>
                          select({ ...edit, [f]: e.target.value.split("\n") })
                        }
                      />
                    </label>
                  ))}
                  <label>
                    兼容性说明
                    <input
                      value={edit.Compatibility}
                      onChange={(e) =>
                        select({ ...edit, Compatibility: e.target.value })
                      }
                    />
                  </label>
                  <button
                    className="btn"
                    onClick={() =>
                      select({
                        ...edit,
                        Features: arr(edit.Features.join("\n")),
                        Changes: arr(edit.Changes.join("\n")),
                      })
                    }
                  >
                    保存说明
                  </button>{" "}
                  <button type="button" onClick={() => select(null)}>
                    取消
                  </button>
                </form>
              )}
              {!history.length && (
                <p className="notice">
                  暂无已发布版本。可在此上传新版本，或通过官网 CLI 提交草稿。
                </p>
              )}
              {history.map((r) => (
                <div className="line" key={r.ID}>
                  <div>
                    <b>
                      v{r.Version} · {platformLabel(r.Platform)}
                    </b>
                    <small>
                      {r.Title}　
                      {r.Reason ? "已撤回 · " + r.Reason : time(r.At)}
                    </small>
                  </div>
                  <a target="_blank" href={"/history?id=" + r.ID}>
                    查看
                  </a>
                  <button
                    onClick={() => {
                      showUpload(false);
                      select(r);
                    }}
                  >
                    编辑说明
                  </button>
                  {!r.Reason && (
                    <button
                      onClick={() => {
                        const Reason = prompt(
                          "确认撤回 " +
                            r.Platform +
                            " " +
                            r.Version +
                            "？请输入原因",
                        );
                        if (Reason)
                          run("withdraw", { ID: r.ID, Reason }, "已撤回");
                      }}
                    >
                      撤回
                    </button>
                  )}
                </div>
              ))}
              <h2>发布任务</h2>
              {(s.Jobs || []).map((j) => (
                <details key={j.ID}>
                  <summary>
                    {j.State === "draft" && j.Released?.length
                      ? "部分已发布"
                      : states[j.State]}
                    　
                    {j.Files.map(
                      (f) =>
                        platformLabel(f.Item.Platform) + " v" + f.Item.Version,
                    ).join("、")}
                  </summary>
                  <small>
                    {j.ID} {j.Error}
                  </small>
                  {j.Files.map(({ Item: r }) => (
                    <p key={r.Platform}>
                      <b>
                        {platformLabel(r.Platform)} · v{r.Version} · 构建{" "}
                        {r.Build}
                      </b>
                      　{r.Title}
                      <br />
                      本次更新 · {r.Changes.join("、")}
                      <br />
                      功能 · {r.Features.join("、")}
                      <br />
                      {r.Compatibility && (
                        <>
                          兼容性 · {r.Compatibility}
                          <br />
                        </>
                      )}
                      {r.Name} {r.Hash}
                      <br />
                      {j.State === "draft" &&
                        (j.Released?.includes(r.Platform) ? (
                          <b>已发布</b>
                        ) : (
                          <button
                            className="btn"
                            onClick={() =>
                              confirm(
                                "仅发布 " +
                                  platformLabel(r.Platform) +
                                  " v" +
                                  r.Version +
                                  "？其他平台保持原状态。",
                              ) &&
                              run(
                                "publish",
                                { ID: j.ID, Platform: r.Platform },
                                platformLabel(r.Platform) + " 已发布",
                              )
                            }
                          >
                            确认发布 {platformLabel(r.Platform)}
                          </button>
                        ))}
                    </p>
                  ))}
                </details>
              ))}
            </>
          )}
          {page === 1 && (
            <>
              <p>配置腾讯云 COS，用于上传安装包和备份官网数据。</p>
              <h2>
                <CloudUpload />
                腾讯云 COS
              </h2>
              <div className="formgrid">
                <label>
                  存储桶
                  <input
                    placeholder="bearlist-1250000000"
                    value={storage.Bucket}
                    onChange={(e) =>
                      changeStorage({ ...storage, Bucket: e.target.value })
                    }
                  />
                </label>
                <label>
                  所属地域
                  <input
                    list="regions"
                    placeholder="ap-guangzhou"
                    value={storage.Region}
                    onChange={(e) =>
                      changeStorage({ ...storage, Region: e.target.value })
                    }
                  />
                  <datalist id="regions">
                    {[
                      "ap-guangzhou",
                      "ap-shanghai",
                      "ap-beijing",
                      "ap-chengdu",
                      "ap-hongkong",
                    ].map((x) => (
                      <option key={x}>{x}</option>
                    ))}
                  </datalist>
                </label>
                <label>
                  访问凭证
                  <select
                    value={storage.Mode}
                    onChange={(e) =>
                      changeStorage({ ...storage, Mode: e.target.value })
                    }
                  >
                    <option value="managed">后台配置密钥</option>
                    <option value="role">CVM 服务角色</option>
                    <option value="env">服务端环境变量</option>
                  </select>
                </label>
                <label>
                  存储目录
                  <input
                    value={storage.Prefix}
                    onChange={(e) =>
                      changeStorage({ ...storage, Prefix: e.target.value })
                    }
                  />
                </label>
              </div>
              {storage.Mode === "managed" ? (
                <>
                  <div className="formgrid cos-keys">
                    <label>
                      SecretId
                      <input
                        autoComplete="off"
                        spellCheck={false}
                        maxLength={128}
                        placeholder={
                          s.SecretIdHint
                            ? "当前 " + s.SecretIdHint
                            : "请输入腾讯云 SecretId"
                        }
                        value={cosId}
                        onChange={(e) => {
                          setCosId(e.target.value);
                          verify(false);
                          say("");
                        }}
                      />
                    </label>
                    <div>
                      <label htmlFor="cos-secret">SecretKey</label>
                      <div className="cos-secret">
                        <input
                          id="cos-secret"
                          autoComplete="new-password"
                          spellCheck={false}
                          type={visible ? "text" : "password"}
                          maxLength={256}
                          placeholder={
                            s.SecretIdHint
                              ? "已加密保存"
                              : "请输入腾讯云 SecretKey"
                          }
                          value={cosKey}
                          onChange={(e) => {
                            setCosKey(e.target.value);
                            verify(false);
                            say("");
                          }}
                        />
                        <button
                          type="button"
                          aria-label={visible ? "隐藏密钥" : "显示密钥"}
                          onClick={() => reveal(!visible)}
                        >
                          {visible ? <EyeOff /> : <Eye />}
                        </button>
                      </div>
                    </div>
                  </div>
                  <small className="cos-help">
                    {s.SecretIdHint
                      ? "两项留空可沿用当前密钥。更换时请同时填写两项，并保留历史安装包和备份的访问权限。"
                      : "建议使用仅有目标目录读写和删除权限的子账号。密钥加密保存，保存后立即生效。"}
                  </small>
                </>
              ) : (
                <small className="cos-help">
                  {storage.Mode === "role"
                    ? "请先为腾讯云 CVM 实例绑定有 COS 权限的服务角色。"
                    : "请在官网容器中设置 COS_SECRET_ID 和 COS_SECRET_KEY。"}
                </small>
              )}
              <div className="actions">
                <button
                  className="btn"
                  onClick={() => run("test", storageInput)}
                >
                  测试连接
                </button>
                <button
                  disabled={!checked}
                  className="btn"
                  onClick={() =>
                    run("enable", storageInput, "对象存储已启用，新配置已生效")
                  }
                >
                  保存并启用
                </button>
              </div>
              <hr />
              <h2>CLI 发布地址</h2>
              <div className="copy">
                <input readOnly value={s.URL} />
                <button
                  aria-label="复制"
                  onClick={() =>
                    navigator.clipboard
                      .writeText(s.URL)
                      .then(() => say("已复制"))
                  }
                >
                  <Copy />
                </button>
              </div>
              <p>CLI 使用官网地址申请临时上传链接。</p>
            </>
          )}
          {page === 2 && (
            <>
              <p>将官网 SQLite 数据库加密备份至腾讯云 COS。</p>
              <hr />
              {!s.Enabled && <p className="notice">请先启用对象存储。</p>}
              {records[0]?.Error && (
                <p role="alert">上次备份失败 · {records[0].Error}</p>
              )}
              <h2>
                自动备份{" "}
                <input
                  type="checkbox"
                  role="switch"
                  aria-label="自动备份"
                  checked={plan.On}
                  onChange={(e) => schedule({ ...plan, On: e.target.checked })}
                />
              </h2>
              <div className="formgrid three">
                <label>
                  备份频率
                  <select
                    value={plan.Weekday}
                    onChange={(e) =>
                      schedule({ ...plan, Weekday: +e.target.value })
                    }
                  >
                    <option value={-1}>每天</option>
                    {Array.from("日一二三四五六").map((d, i) => (
                      <option key={i} value={i}>
                        每周{d}
                      </option>
                    ))}
                  </select>
                </label>
                <label>
                  执行时间（北京时间）
                  <input
                    type="time"
                    value={plan.Time}
                    onChange={(e) =>
                      schedule({ ...plan, Time: e.target.value })
                    }
                  />
                </label>
                <label>
                  保留天数
                  <input
                    type="number"
                    min="1"
                    max="3650"
                    value={plan.Days}
                    onChange={(e) =>
                      schedule({ ...plan, Days: +e.target.value })
                    }
                  />
                </label>
              </div>
              <label>备份目录</label>
              <div className="copy">
                <input readOnly value="backups/website/" />
                <button onClick={() => go(1)}>对象存储设置 ↗</button>
              </div>
              <details className="bucket">
                <summary>
                  {plan.Bucket
                    ? "独立备份桶 · " + plan.Bucket
                    : "备份桶 · 沿用对象存储配置"}
                </summary>
                <div className="formgrid">
                  <label>
                    独立备份桶（可选）
                    <input
                      placeholder="留空沿用当前桶"
                      value={plan.Bucket}
                      onChange={(e) =>
                        schedule({ ...plan, Bucket: e.target.value })
                      }
                    />
                  </label>
                  <label>
                    所属地域
                    <input
                      placeholder="ap-guangzhou"
                      value={plan.Region}
                      onChange={(e) =>
                        schedule({ ...plan, Region: e.target.value })
                      }
                    />
                  </label>
                </div>
              </details>
              <div className="split">
                <small>
                  {plan.On ? "下次备份　" + next(plan) : "自动备份已关闭"}
                </small>
                <button
                  className="btn"
                  onClick={() => run("plan", plan, "备份设置已保存")}
                >
                  保存设置
                </button>
              </div>
              <div className="split">
                <h2>备份记录</h2>
                <button aria-label="刷新" onClick={() => run()}>
                  <RefreshCw />
                </button>
              </div>
              {snap && (
                <div className="notice">
                  <button onClick={() => view(null)}>关闭</button>　{snap.ID}
                  <br />
                  {snap.Error || "SHA-256 " + snap.Hash}
                </div>
              )}
              <div className="table">
                <table>
                  <thead>
                    <tr>
                      {["备份时间", "方式", "大小", "状态", "操作"].map((x) => (
                        <th key={x}>{x}</th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {records.map((b) => (
                      <tr key={b.ID}>
                        <td>{time(b.At)}</td>
                        <td>{b.Auto ? "自动" : "手动"}</td>
                        <td>{(b.Size / 1024).toFixed(1)} KB</td>
                        <td>
                          {b.Error ? (
                            "失败"
                          ) : (
                            <span className="green">
                              <CheckCircle /> 已验证
                            </span>
                          )}
                        </td>
                        <td>
                          <button onClick={() => view(b)}>详情</button>　
                          {b.Error ? (
                            <button onClick={() => run("backup")}>重试</button>
                          ) : (
                            <button
                              onClick={() => {
                                if (
                                  confirm(
                                    "将官网版本和功能清单恢复至 " +
                                      time(b.At) +
                                      "。后续发布会移除，已撤回版本继续撤回。恢复前将自动备份，所有令牌和会话将失效。",
                                  ) &&
                                  prompt("输入「恢复」继续") === "恢复"
                                )
                                  run(
                                    "restore",
                                    { ID: b.ID, Confirm: "恢复" },
                                    "已恢复，请重新登录",
                                  );
                              }}
                            >
                              恢复
                            </button>
                          )}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              {!records.length && <p>暂无备份记录</p>}
            </>
          )}
          {page === 3 && (
            <>
              <p>每个构建环境使用独立的发布令牌。</p>
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  const f = new FormData(e.currentTarget);
                  run("token", {
                    Name: f.get("name"),
                    Scope: f.get("scope"),
                    Expires:
                      Math.floor(Date.now() / 1000) +
                      Number(f.get("days")) * 86400,
                    Publish: f.has("publish"),
                  });
                }}
              >
                <div className="formgrid three">
                  <label>
                    名称
                    <input
                      name="name"
                      required
                      maxLength={40}
                      placeholder="例如 Jenkins"
                    />
                  </label>
                  <label>
                    平台
                    <select name="scope">
                      <option value="*">全部平台</option>
                      {platforms.map((x) => (
                        <option key={x}>{x}</option>
                      ))}
                    </select>
                  </label>
                  <label>
                    有效天数
                    <input
                      name="days"
                      type="number"
                      min="1"
                      max="365"
                      defaultValue={30}
                      required
                    />
                  </label>
                </div>
                <p>
                  <input type="checkbox" name="publish" id="pub" />
                  <label htmlFor="pub">
                    允许直接发布（未勾选时只能上传草稿）
                  </label>
                </p>
                <button className="btn">创建令牌</button>
              </form>
              {secret && (
                <div className="notice">
                  请立即复制，仅显示一次
                  <input
                    value={secret}
                    onFocus={(e) => e.target.select()}
                    readOnly
                  />
                  <button onClick={() => key("")}>关闭</button>
                </div>
              )}
              {(s.Tokens || []).map((t) => (
                <div className="line" key={t.ID}>
                  <b>{t.Name}</b>
                  {t.Scope} · {t.Publish ? "直接发布" : "仅草稿"}
                  <small>{time(t.Expires)} 到期</small>
                  <button
                    onClick={() =>
                      confirm("撤销此令牌？") && run("revoke", { ID: t.ID })
                    }
                  >
                    撤销
                  </button>
                </div>
              ))}
            </>
          )}
          {page === 4 &&
            (s.Logs || []).map((x, i) => (
              <div className="line" key={i}>
                <small>{time(x.At)}</small>
                {x.Event}
              </div>
            ))}
        </fieldset>
      </main>
    </div>
  );
}
