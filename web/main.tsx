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
  Monitor,
  Info,
  Apple,
  Tag,
  Smartphone,
  Terminal,
  CircleHelp,
  History as HistoryIcon,
} from "lucide-react";
import "./style.css";
import MetricsChoice from "./MetricsChoice";
import "./downloads.css";
import { WindowsLinks, WindowsInstall } from "./WindowsDownload";
import { ApkNav, ApkPage, ScanApk, apkPage, wechat } from "./ApkDownload";
const Admin = lazy(() => import("./Admin"));
const ua = navigator.userAgent;
const sys = /HarmonyOS|OpenHarmony/i.test(ua)
  ? "harmony"
  : /Android/i.test(ua)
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
const mobile = ["android", "ios", "mobile", "harmony"].includes(sys);
const pc = ["windows", "linux", "darwin"];
const names: Record<string, string> = {
  android: "Android",
  harmony: "HarmonyOS",
  ios: "iOS",
  darwin: "macOS",
  windows: "Windows",
  linux: "Linux",
  mobile: "移动",
  unknown: "",
};
const route = location.pathname;
const apk =
  route === "/download"
    ? new URLSearchParams(location.search).get("apk")
    : null;
if (mobile) document.body.classList.add("mobile");
const pages = ["功能介绍", "下载中心", "版本历史"];
const paths = ["/", "/download", "/history"];
const selected = new URLSearchParams(location.search).get("id");
export type Row = {
  Build: number;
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
  UnsignedMSIX?: boolean;
  Signed?: { UnsignedMSIX?: boolean };
};
const platform = (r: Row) => r.Platform.split("-")[0];
const arch = (r: Row) =>
  ({ amd64: "x64", arm64: "ARM64" })[r.Platform.split("-")[1]] || "";
const fmt = (r: Row) => r.Name.split(".").pop()?.toUpperCase();
const size = (r: Row) => (r.Size / 1048576).toFixed(1) + " MB";
function downloadLink(r: Row) {
  if (wechat && r.Platform === "android") return apkPage(r);
  return (
    r.Store ||
    "/downloads/" +
      encodeURIComponent(r.ID) +
      "?platform=" +
      encodeURIComponent(r.Platform)
  );
}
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
      小熊日程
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
    "登录后即可同步任务、指派负责人并通过评论沟通。",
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
          小熊日程<span>─　□　╳</span>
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
  const available = sys === "ios" ? [] : latest(rows, sys),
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
                  小熊日程陪你安排每一天。
                </>
              )}
            </p>
            <div className="cta">
              {mobile && !r ? (
                <a className="btn" href="/download">
                  <Smartphone /> 查看下载选项
                </a>
              ) : (
                <a
                  className="btn"
                  href={direct ? downloadLink(r) : "/download"}
                >
                  {r ? <Icon os={sys} /> : <Download />}
                  {r
                    ? sys == "ios"
                      ? "前往 App Store"
                      : "下载 " + names[sys] + " 版"
                    : "查看下载选项"}
                </a>
              )}
              {direct && (
                <a href="/download">
                  {mobile ? "其他手机版本" : "其他平台"} <ArrowRight />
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
function Hash({ r, label = "SHA-256" }: { r: Row; label?: string }) {
  const [open, set] = useState(false);
  return (
    <span className="hash">
      <button aria-expanded={open} onClick={() => set(!open)}>
        {label} <ChevronDown />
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
    <a className={primary ? "btn" : "filelink"} href={downloadLink(r)}>
      <Download />
      {r.Store ? "前往 App Store" : primary ? "下载安装包" : "下载 " + fmt(r) + (r.UnsignedMSIX ? "（未签名）" : "")}
    </a>
  );
}
function DownloadIcon({ os }: { os: string }) {
  if (os === "android")
    return (
      <svg aria-hidden="true" viewBox="0 0 24 24" fill="currentColor">
        <path d="M1 18A11 11 0 0 1 23 18H1" />
        <path
          d="M7 10L4 5M17 10L20 5"
          stroke="currentColor"
          strokeWidth="1.6"
          strokeLinecap="round"
        />
        <g fill="white">
          <circle cx="7.5" cy="13.8" r="1.15" />
          <circle cx="16.5" cy="13.8" r="1.15" />
        </g>
      </svg>
    );
  if (os === "harmony")
    return (
      <svg
        aria-hidden="true"
        viewBox="0 0 24 24"
        stroke="currentColor"
        strokeWidth="2.4"
        fill="none"
      >
        <circle cx="12" cy="10" r="7.5" />
        <path d="M7 21.4H17" />
      </svg>
    );
  if (os === "linux") return <Terminal />;
  return <Icon os={os} />;
}
const guide: Record<string, string> = {
  windows:
    "已安装 MSI 版？请继续使用 MSI 更新。安装前，先从系统托盘退出小熊日程。",
  darwin:
    "退出小熊日程，打开 PKG 文件，按提示完成安装。请确认 Mac 的芯片类型与安装包一致。",
  linux:
    "退出小熊日程，用系统的软件安装器打开 DEB 文件。请确认架构与系统匹配。",
  android: "请在安卓手机上打开下载的 APK 文件，按系统提示完成安装。",
};
const descriptions: Record<string, string> = {
  windows: "Windows 电脑",
  darwin: "Mac 电脑",
  linux: "Debian / Ubuntu",
  android: "安卓手机",
  ios: "iPhone",
  harmony: "鸿蒙原生版",
};
function Downloads({ rows }: { rows: Row[] }) {
  const [phone, setPhone] = useState(mobile);
  const [help, toggle] = useState(false);
  const os = sys === "mobile" || sys === "unknown" ? "" : sys;
  const windows = latest(rows, "windows");
  const msi = windows.find((r) => r.Platform === "windows-amd64");
  const msix = windows.find((r) => r.Platform === "windows-amd64-msix" && (!msi || r.Version === msi.Version));
  const installer = (r?: Row) => r && ({
    href: downloadLink(r), hash: r.Hash, size: size(r), compatibility: r.Compatibility, unsigned: r.UnsignedMSIX,
  });
  const options = { msi: installer(msi), msix: installer(msix) };
  const packages = (target: string) =>
    target === "windows" ? (msi ? [msi] : msix ? [msix] : []) :
    ["ios", "harmony"].includes(target) ? [] : latest(rows, target);
  const current = packages(os);
  const first = current.length === 1 ? current[0] : null;
  function spec(r: Row) {
    const cpu =
      r.Platform === "darwin-arm64"
        ? "Apple 芯片"
        : r.Platform === "darwin-amd64"
          ? "Intel x64"
          : arch(r);
    return [cpu, fmt(r), size(r)].filter(Boolean).join(" · ");
  }
  function row(target: string, r?: Row) {
    return (
      <div className="dl-row" key={r?.Platform || target}>
        <span className={"dl-icon " + target}>
          <DownloadIcon os={target} />
        </span>
        <div>
          <b>{names[target]}</b>
          <small>
            {r && target === "windows"
              ? arch(r) + " · v" + r.Version
              : r ? spec(r) : descriptions[target]}
          </small>
        </div>
        {r ? (
          <div className="dl-actions">
            {target === "android" && !mobile && <ScanApk row={r} />}
            {target === "windows" ? (
              <WindowsLinks compact {...options} />
            ) : (
              <a aria-label={"下载 " + names[target] + " " + spec(r)} href={downloadLink(r)}>
                <Download />{fmt(r)}
              </a>
            )}
          </div>
        ) : (
          <span className="dl-later">稍后提供</span>
        )}
      </div>
    );
  }
  function group(devices: string[], isPhone: boolean) {
    return (
      <section className={"dl-group" + (phone === isPhone ? " visible" : "")}>
        <h3>
          {isPhone ? (
            <>
              <Smartphone />
              手机端
            </>
          ) : (
            <>
              <Monitor />
              电脑端
            </>
          )}
        </h3>
        {devices.map((target) => {
          const entries = packages(target);
          return entries.length
            ? entries.map((r) => row(target, r))
            : row(target);
        })}
      </section>
    );
  }
  return (
    <main className="download-center">
      <div className="dl-top">
        <h1>下载小熊日程</h1>
        <a href="/history">
          <HistoryIcon />
          版本历史
        </a>
      </div>
      <section className={"dl-hero" + (mobile ? " handheld" : "")}>
        <div className="dl-art" aria-hidden="true">
          <span>✦</span>
          <i className="bear" />
          <span>✦</span>
        </div>
        <div className="dl-kicker">{os ? "适合当前设备" : "选择你的设备"}</div>
        <h2 className={os === "harmony" ? "long" : ""}>
          <span className={"dl-icon " + os}>
            <DownloadIcon os={os} />
          </span>
          {os ? names[os] + " 版" : "小熊日程"}
        </h2>
        <p>
          {first
            ? "v" + first.Version + " · " + (os === "windows" ? "Windows x64" : spec(first))
            : current.length
              ? "请选择适合的处理器架构"
              : os
                ? "稍后提供"
                : "查看各平台安装包"}
        </p>
        {os === "windows" && first ? (
          <WindowsInstall {...options} />
        ) : (
          <div className="dl-links">
            {first ? (
              <>
                <a className="dl-primary" href={downloadLink(first)}>
                  <Download />
                  下载 {names[os]} 版
                </a>
                <button aria-expanded={help} onClick={() => toggle(!help)}>
                  <CircleHelp />
                  安装指南
                </button>
                {first.Hash && <Hash r={first} label={mobile ? "文件校验" : "SHA-256"} />}
              </>
            ) : (
              <a
                href="#platforms"
                className="dl-primary"
                onClick={() => setPhone(current.length ? false : mobile)}
              >
                {current.length ? "选择安装包" : "查看其他平台"}
                <ArrowDown />
              </a>
            )}
          </div>
        )}
      </section>
      {help && first && (
        <div className="dl-help">
          <b>安装指南</b>
          <p>{guide[os]}</p>
          {first.Compatibility && <p>{first.Compatibility}</p>}
        </div>
      )}
      <div className="dl-tabs" id="platforms">
        <h2>{mobile ? (os ? "其他手机版本" : "手机版本") : "全部平台"}</h2>
        {!mobile && <>
          <button aria-pressed={phone} onClick={() => setPhone(true)}>手机端</button>
          <button aria-pressed={!phone} onClick={() => setPhone(false)}>电脑端</button>
        </>}
      </div>
      <div className="dl-grid">
        {!mobile && group(["windows", "darwin", "linux"], false)}
        {group(["android", "harmony", "ios"].filter((target) => !mobile || target !== os), true)}
      </div>
      <p className="dl-tip">
        <Info />
        {wechat && os === "android" && first
          ? "微信内请点右上角「···」，选择「在浏览器打开」后下载。"
          : first
            ? guide[os]
            : "登录同一账号，即可在不同设备间同步清单。"}
      </p>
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
            {group.map((v) => (
              <div className="notes" key={v.ID}>
                <b>
                  {names[platform(v)]} {arch(v)} {platform(v) === "windows" && fmt(v)} · {v.Title}
                </b>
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
    const query = new URLSearchParams({
      device: route === "/download" ? "downloads" : sys === "harmony" ? "mobile" : sys,
    });
    if (apk !== null) query.set("apk", apk);
    fetch("/api/catalog?" + query)
      .then((r) => {
        if (!r.ok) throw Error();
        return r.json();
      })
      .then((items: Row[]) => set(mobile ? items.filter((r) => ["android", "ios"].includes(r.Platform)) : items))
      .catch(() => fail(true));
  }, []);
  return (
    <>
      {apk === null ? (
        <Header />
      ) : (
        <header>
          <div className="wrap apk-header">
            <Brand />
            <ApkNav
              guide={!!rows?.length && sys !== "ios" && sys !== "harmony"}
            />
          </div>
        </header>
      )}
      {failed ? (
        <div className="empty">
          <a href={route + location.search}>加载失败，点击重试</a>
        </div>
      ) : !rows ? null : apk !== null ? (
        <ApkPage
          row={rows.find(
            (r) => r.Platform === "android" && r.ID === apk && !r.Reason,
          )}
          os={sys}
        />
      ) : route == "/download" ? (
        <Downloads rows={rows} />
      ) : route == "/history" ? (
        <History rows={rows} />
      ) : (
        <Home rows={rows} />
      )}
      <footer
        className={"release-policy wrap" + (apk !== null ? " apk-footer" : "")}
      >
        <a href="https://github.com/bearlist-app/app/blob/main/CODE_SIGNING.md">
          Code signing policy
        </a>
        <a href="https://github.com/bearlist-app/app/blob/main/PRIVACY.md">
          客户端隐私说明
        </a>
        {!mobile && apk === null && (
          <small>
            小熊日程计划申请 SignPath Foundation 免费代码签名。Windows
            安装包的签名状态请以文件属性为准。
          </small>
        )}
        <MetricsChoice page={apk!==null?"apk":route==="/download"?"download":route==="/history"?"history":"home"} />
      </footer>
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
