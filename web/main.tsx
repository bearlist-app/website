import React, { useState, useEffect, lazy, Suspense } from "react";
import { createRoot } from "react-dom/client";
import {
  Calendar,
  Sun,
  Inbox,
  Columns2,
  Activity,
  SquareCheck,
  LayoutGrid,
  Users,
  ArrowRight,
  ArrowDown,
  Flag,
  Plus,
  Menu,
  X,
  Clock,
  Download,
  Search,
  ChevronDown,
  ChevronUp,
  Layers,
  Monitor,
  Info,
  Apple,
  Tag,
  Smartphone,
} from "lucide-react";
import "./style.css";
const Admin = lazy(() => import("./Admin"));
const ua = navigator.userAgent;
const sys = /Android/i.test(ua)
  ? "android"
  : /iPhone|iPod|iPad/i.test(ua) ||
      (/Mac/i.test(navigator.platform) && navigator.maxTouchPoints > 1)
    ? "ios"
    : /Mobile/i.test(ua)
      ? "mobile"
      : /Windows/i.test(ua)
        ? "windows"
        : /Macintosh/i.test(ua)
          ? "darwin"
          : /Linux/i.test(ua)
            ? "linux"
            : "unknown";
const mobile = ["android", "ios", "mobile"].includes(sys);
const pc = ["windows", "linux", "darwin"];
const names: Record<string, string> = {
  android: "Android",
  ios: "iOS",
  darwin: "macOS",
  windows: "Windows",
  linux: "Linux",
  mobile: "移动",
  unknown: "",
};
const route = location.pathname;
if (mobile) document.body.classList.add("mobile");
const pages = ["功能介绍", "下载中心", "版本历史"];
const paths = ["/", "/download", "/history"];
const selected = new URLSearchParams(location.search).get("id");
export type Row = {
  ID: string;
  Platform: string;
  Version: string;
  Name: string;
  At: number;
  Size: number;
  Hash: string;
  Title: string;
  Changes: string[];
  Features: string[];
  Compatibility: string;
  Reason: string;
  Store: string;
};
const platform = (r: Row) => r.Platform.split("-")[0];
const arch = (r: Row) =>
  ({ amd64: "x64", arm64: "ARM64" })[r.Platform.split("-")[1]] || "";
const fmt = (r: Row) => r.Name.split(".").pop()?.toUpperCase();
const size = (r: Row) => (r.Size / 1048576).toFixed(1) + " MB";
const date = (t: number) =>
  new Date(t * 1000 + 8 * 3600000)
    .toISOString()
    .slice(0, 10)
    .replaceAll("-", ".");
const latest = (rs: Row[], os: string) =>
  rs
    .filter((r) => !r.Reason && platform(r) === os)
    .filter(
      (r, i, all) => all.findIndex((x) => x.Platform === r.Platform) === i,
    );
function Icon({ os }: { os: string }) {
  if (os == "windows")
    return (
      <svg viewBox="0 0 22 22" fill="currentColor" aria-hidden="true">
        <path d="M1 4L9.5 2.8V10H1ZM11 2.6L21 1V10H11ZM1 11.5H9.5V19.2L1 18ZM11 11.5H21V21L11 19.5Z" />
      </svg>
    );
  if (os == "ios" || os == "darwin") return <Apple />;
  if (os == "android") return <Smartphone />;
  return <Monitor />;
}
function Brand() {
  return (
    <a className="brand" href="/">
      <img src="/logo.png" alt="" />
      小熊清单
    </a>
  );
}
function Header() {
  const [open, toggle] = useState(false);
  return (
    <header>
      <div className="wrap">
        <Brand />
        <nav className={open ? "open" : ""}>
          {paths.map((p, i) => (
            <a key={p} className={route == p ? "on" : ""} href={p}>
              {pages[i]}
            </a>
          ))}
        </nav>
        <button
          className="menu"
          aria-label="导航"
          onClick={() => toggle(!open)}
        >
          {open ? <X /> : <Menu />}
        </button>
      </div>
    </header>
  );
}
const tabs = ["任务清单", "日历与看板", "习惯打卡", "桌面小组件", "同步与协作"];
const glyphs = [SquareCheck, Calendar, Activity, LayoutGrid, Users];
const demos = [
  [
    "一句话，记下待办",
    "输入时间、标签和优先级，自动整理成任务。",
    "明天下午3点 开会 #项目 !!!",
    "开会",
    "明天 15:00",
    "项目",
  ],
  [
    "换个视角，安排日程",
    "在日历里安排时间，拖动看板上的任务更新进度。",
    "周三  ·  产品迭代",
    "确认设计稿",
    "11:30",
    "进行中",
  ],
  [
    "每天一点，养成习惯",
    "按日打卡，查看累计次数和连续天数。",
    "一  ·  二  ·  三  ·  四  ·  五  ·  六  ·  日",
    "读书半小时",
    "连续 7 天",
    "已打卡",
  ],
  [
    "常用清单，放在桌面",
    "任务、日历、四象限、习惯与纪念日可独立开关。",
    "桌面小组件  ·  今天",
    "晚饭后散步",
    "20:00",
    "生活",
  ],
  [
    "共享清单，分工更清楚",
    "登录配套服务，同步任务、指派负责人并通过评论沟通。",
    "共享清单  ·  团队计划",
    "整理会议纪要",
    "小林",
    "已指派",
  ],
];
function Features() {
  const [n, set] = useState(0);
  const d = demos[n];
  return (
    <section id="features" className="wrap">
      <div className="tabs">
        {tabs.map((t, i) => {
          const I = glyphs[i];
          return mobile && i > 2 ? null : (
            <button
              key={t}
              className={i === n ? "on" : ""}
              onClick={() => set(i)}
            >
              <I />
              {mobile && i === 1 ? "日历" : t}
            </button>
          );
        })}
      </div>
      <div className="demo">
        <div>
          <h2>{mobile && n === 1 ? "查看每日日程" : d[0]}</h2>
          <p>{mobile && n === 1 ? "选择日期，查看当天的任务与安排。" : d[1]}</p>
        </div>
        <div className="sample">
          <div>{d[2]}</div>
          <ArrowDown />
          <div>
            <SquareCheck />
            {d[3]}
            <small>{d[4]}</small>
            <em>
              <Tag />
              {d[5]}
            </em>
            {!n && <Flag color="#ef4757" />}
          </div>
        </div>
      </div>
    </section>
  );
}
function Preview() {
  const [done, set] = useState<number[]>([]);
  return (
    <div className="preview">
      {!mobile && (
        <div className="bar">
          <img src="/logo.png" />
          小熊清单<span>─　□　╳</span>
        </div>
      )}
      <div className="app">
        {!mobile && (
          <aside>
            {["今天", "收集箱", "日历", "看板", "习惯"].map((t, i) => {
              const I = [Sun, Inbox, Calendar, Columns2, Activity][i];
              return (
                <div key={t}>
                  <I />
                  {t}
                </div>
              );
            })}
          </aside>
        )}
        <div className="tasks">
          <strong>
            今天{" "}
            <span>
              <Plus />
              {!mobile && "添加任务"}
            </span>
          </strong>
          {(mobile
            ? ["晨跑", "取快递", "读书半小时"]
            : ["整理会议纪要", "确认设计稿", "取快递", "晚饭后散步"]
          ).map((t, i) => (
            <label key={t}>
              <input
                checked={done.includes(i)}
                onChange={() =>
                  set(
                    done.includes(i)
                      ? done.filter((k) => k !== i)
                      : [...done, i],
                  )
                }
                type="checkbox"
              />
              <b>{t}</b>
              <small>
                {
                  (mobile
                    ? ["07:00", "10:00", "20:30"]
                    : ["10:00", "11:30", "16:30", "20:00"])[i]
                }
              </small>
              <Flag color={["#ed5258", "#efa733", "#6995ff", "#bbb"][i]} />
            </label>
          ))}
          {mobile && (
            <div className="bottom">今天　　 日历　　 习惯　　 更多</div>
          )}
        </div>
      </div>
      <i className="bear pencil" />
    </div>
  );
}
function Home({ rows }: { rows: Row[] }) {
  const available = latest(rows, sys),
    r = available[0],
    direct = available.length === 1;
  return (
    <>
      <section className="sky">
        <div className="wrap hero">
          <div>
            <h1>
              把今天的事，
              <br />
              一件件<span className="mark">做好</span>。
            </h1>
            <p>
              记下任务，排好日程，养成习惯。
              {!mobile && (
                <>
                  <br />
                  小熊清单陪你安排每一天。
                </>
              )}
            </p>
            <div className="cta">
              {mobile && !r ? (
                <a href="#features">
                  了解功能 <ArrowDown />
                </a>
              ) : (
                <a
                  className="btn"
                  href={direct ? r.Store || "/downloads/" + r.ID : "/download"}
                >
                  {r ? <Icon os={sys} /> : <Download />}
                  {r
                    ? sys == "ios"
                      ? "前往 App Store"
                      : "下载 " + names[sys] + " 版"
                    : "查看下载选项"}
                </a>
              )}
              {!mobile && r && (
                <a href="/download">
                  其他平台 <ArrowRight />
                </a>
              )}
            </div>
            {direct && (
              <small>
                v{r.Version}　·　{names[sys]} {arch(r)}{" "}
                {r.Name && " · " + fmt(r)}
              </small>
            )}
          </div>
          <Preview />
        </div>
      </section>
      <Features />
    </>
  );
}
function Hash({ r }: { r: Row }) {
  const [open, set] = useState(false);
  return (
    <span className="hash">
      <button onClick={() => set(!open)}>
        SHA-256 <ChevronDown />
      </button>
      {open && (
        <code
          onClick={(e) =>
            window.getSelection()?.selectAllChildren(e.currentTarget)
          }
        >
          {r.Hash}
        </code>
      )}
    </span>
  );
}
function FileLink({
  r,
  primary = false,
  old = false,
}: {
  r: Row;
  primary?: boolean;
  old?: boolean;
}) {
  if (r.Reason) return <small>已撤回</small>;
  if (r.Store && old) return <small>该版本暂无分发链接</small>;
  return (
    <a
      className={primary ? "btn" : "filelink"}
      href={r.Store || "/downloads/" + r.ID}
    >
      <Download />
      {r.Store ? "前往 App Store" : primary ? "下载安装包" : "下载 " + fmt(r)}
    </a>
  );
}
function Downloads({ rows }: { rows: Row[] }) {
  const systems = mobile ? (sys == "mobile" ? ["ios", "android"] : [sys]) : pc;
  const first = systems.includes(sys) ? sys : systems[0];
  const block = (os: string, big: boolean) => {
    const entries = latest(rows, os);
    return (
      <div key={os} className={big ? "recommended" : "line"}>
        {big && <i className={"bear " + (mobile ? "phone" : "peek")} />}
        <strong>
          <Icon os={os} />
          {names[os]}
          {big && " 版"}
        </strong>
        {!entries.length ? (
          <small className="unavailable">
            {mobile ? "暂未开放下载" : "暂无安装包"}
          </small>
        ) : (
          <div className="entries">
            {entries.map((r) => (
              <div key={r.ID}>
                <small>
                  v{r.Version}　{arch(r)}　{r.Name && fmt(r) + "　" + size(r)}
                </small>
                <FileLink r={r} primary={big} />
                {r.Hash && <Hash r={r} />}
              </div>
            ))}
          </div>
        )}
      </div>
    );
  };
  return (
    <main className="wrap downloads">
      <div className="heading">
        <div>
          <h1>下载小熊清单</h1>
          {!mobile && <p>选择你的设备，获取对应版本。</p>}
        </div>
        {!mobile && (
          <a href="/history">
            <Clock />
            查看版本历史 <ArrowRight />
          </a>
        )}
      </div>
      {block(first, true)}
      {!mobile && <h2>其他平台</h2>}
      {systems.filter((x) => x !== first).map((x) => block(x, false))}
      {mobile ? (
        <>
          <a className="line" href="/#features">
            了解功能 <ArrowRight />
          </a>
          <a className="line" href="/history">
            版本历史 <ArrowRight />
          </a>
        </>
      ) : (
        <div className="line">
          <strong>
            <Layers />
            自建服务
          </strong>
          <small>Docker Compose　·　amd64 / arm64</small>
          <a href="/deploy">
            部署指南 <ArrowRight />
          </a>
        </div>
      )}
    </main>
  );
}
function Entry({
  group,
  all,
  first,
}: {
  group: Row[];
  all: Row[];
  first: boolean;
}) {
  const [show, toggle] = useState(first),
    [full, set] = useState(false);
  const r = group[0];
  const current = (x: Row) =>
    latest(all, platform(x)).some((y) => y.ID === x.ID);
  return (
    <article>
      <div>
        <h3>
          v{r.Version} {group.every(current) && <em>最新版</em>}
        </h3>
        <small>{date(r.At)}</small>
      </div>
      <div>
        {!show ? (
          <button className="expand" onClick={() => toggle(true)}>
            <b>{r.Title}</b>展开详情与下载 <ChevronDown />
          </button>
        ) : (
          <>
            <div className="switch">
              <button className={!full ? "on" : ""} onClick={() => set(false)}>
                更新内容
              </button>
              <button className={full ? "on" : ""} onClick={() => set(true)}>
                完整功能清单
              </button>
              <button aria-label="折叠" onClick={() => toggle(false)}>
                <ChevronUp />
              </button>
            </div>
            {group
              .filter(
                (v, i) =>
                  !group
                    .slice(0, i)
                    .some(
                      (x) =>
                        JSON.stringify(full ? x.Features : x.Changes) ===
                          JSON.stringify(full ? v.Features : v.Changes) &&
                        x.Compatibility === v.Compatibility,
                    ),
              )
              .map((v) => (
                <div className="notes" key={v.ID}>
                  {group.length > 1 &&
                    group.some(
                      (x) =>
                        JSON.stringify(full ? x.Features : x.Changes) !==
                        JSON.stringify(full ? v.Features : v.Changes),
                    ) && (
                      <b>
                        {names[platform(v)]} {arch(v)}
                      </b>
                    )}
                  {(full ? v.Features : v.Changes).map((x, i) => (
                    <div key={i}>
                      {!full && /^(新增|优化|修复|移除)/.test(x) ? (
                        <>
                          <span className={x.startsWith("优化") ? "green" : ""}>
                            {x.slice(0, 2)}
                          </span>
                          {x.slice(2)}
                        </>
                      ) : (
                        <>·　{x}</>
                      )}
                    </div>
                  ))}
                  <small>{v.Compatibility}</small>
                </div>
              ))}
            {group.map((x) => (
              <div key={x.ID} className="file">
                <Icon os={platform(x)} />
                {names[platform(x)]} {arch(x)}
                <small>
                  {x.Reason
                    ? "撤回原因 · " + x.Reason
                    : x.Name
                      ? fmt(x) + "　" + size(x)
                      : ""}
                </small>
                {x.Hash && !x.Reason && <Hash r={x} />}
                <FileLink r={x} old={!current(x)} />
              </div>
            ))}
          </>
        )}
      </div>
    </article>
  );
}
function History({ rows }: { rows: Row[] }) {
  const [q, set] = useState(""),
    [os, choose] = useState(
      !selected &&
        !mobile &&
        pc.includes(sys) &&
        rows.some((r) => platform(r) === sys)
        ? sys
        : "",
    );
  const filtered = rows.filter(
    (r) =>
      (!os || os === platform(r)) &&
      [r.Version, "v" + r.Version, r.Title, ...r.Features, ...r.Changes]
        .join(" ")
        .toLowerCase()
        .includes(q.trim().toLowerCase()),
  );
  const versions = Array.from(new Set(filtered.map((r) => r.Version)));
  const focus = filtered.find((r) => r.ID === selected)?.Version;
  return (
    <main className="wrap history">
      <div className="heading">
        <div>
          <h1>版本历史</h1>
          <p>
            {mobile
              ? names[sys] + " 版"
              : "查看每个版本的功能变化，下载对应安装包。"}
          </p>
        </div>
        {!!rows.length && (
          <div className="filters">
            <label>
              <Search />
              <input
                placeholder="搜索版本或功能"
                value={q}
                onChange={(e) => set(e.target.value)}
              />
            </label>
            {!mobile && (
              <select
                value={os}
                aria-label="平台"
                onChange={(e) => choose(e.target.value)}
              >
                <option value="">全部平台</option>
                {pc.map((p) => (
                  <option key={p} value={p}>
                    {names[p]}
                  </option>
                ))}
              </select>
            )}
          </div>
        )}
      </div>
      {versions.length ? (
        <>
          {versions.map((v, i) => (
            <Entry
              key={v + q + os}
              all={rows}
              group={filtered.filter((r) => r.Version === v)}
              first={focus ? focus === v : i == 0}
            />
          ))}
          <p>
            <Info /> 安装旧版本前，请先备份数据。
          </p>
        </>
      ) : (
        <div className="empty">
          <i className="bear calendar" />
          <h2>{rows.length ? "没有匹配的版本" : "暂无版本记录"}</h2>
          <p>
            {rows.length
              ? "请尝试其他关键词。"
              : "发布后可在这里查看更新内容和历史版本。"}
          </p>
          <a href="/">
            返回首页 <ArrowRight />
          </a>
        </div>
      )}
    </main>
  );
}
function Website() {
  const [rows, set] = useState<Row[] | null>(null),
    [failed, fail] = useState(false);
  useEffect(() => {
    fetch("/api/catalog?device=" + sys)
      .then((r) => {
        if (!r.ok) throw Error();
        return r.json();
      })
      .then(set)
      .catch(() => fail(true));
  }, []);
  return (
    <>
      <Header />
      {failed ? (
        <div className="empty">
          <a href={route}>加载失败，点击重试</a>
        </div>
      ) : !rows ? null : route == "/download" ? (
        <Downloads rows={rows} />
      ) : route == "/history" ? (
        <History rows={rows} />
      ) : route == "/deploy" && !mobile ? (
        <main className="wrap guide">
          <h1>自建同步服务</h1>
          <p>
            准备支持 Docker Compose V2 的 Linux 主机，获取小熊清单 Cloud
            部署包并解压。
          </p>
          <p>在部署包目录执行</p>
          <code>docker compose up -d --build --wait</code>
          <p>
            打开本机 8788 端口的 /admin/ 管理服务。远程使用前请设置
            HTTPS、修改管理员密码并配置数据备份。
          </p>
          <a href="/download">返回下载中心</a>
        </main>
      ) : (
        <Home rows={rows} />
      )}
    </>
  );
}
createRoot(document.getElementById("root")!).render(
  route === "/admin" ? (
    <Suspense>
      <Admin />
    </Suspense>
  ) : (
    <Website />
  ),
);
