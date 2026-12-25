import React, { useEffect, useState, useRef } from "react";
import {
  Users,
  Eye,
  Layers,
  Download,
  Apple,
  Terminal,
  RefreshCw,
  CircleHelp,
  CalendarDays,
  ChevronDown,
} from "lucide-react";
import "./analytics.css";
type Counts = {
  Day: string;
  Kind: string;
  Name: string;
  Version: string;
  N: number;
};
type Report = {
  Counts: Counts[];
  Daily: Record<string, number>;
  Pages: Record<string, number>;
  Visitors: number;
  Views: number;
  Active: number;
  Returning: number;
  Landing: number;
  Converted: number;
  Lost: number;
};
type Row = [string, number];
const day = 86400000,
  fmt = (n: number) => n.toLocaleString("en-US"),
  pct = (n: number, t: number) => (t ? ((100 * n) / t).toFixed(1) + "%" : "—");
const iso = (ms: number) => new Date(ms).toISOString().slice(0, 10);
const dateAt = (i: number) => iso(Date.now() + 28800000 + i * day);
const privacySignal =
  navigator.doNotTrack === "1" ||
  (navigator as Navigator & { globalPrivacyControl?: boolean }).globalPrivacyControl;
const blue = "#176bfa",
  purple = "#8454fc",
  green = "#0abfa8",
  orange = "#ff9929";
const colors = [blue, purple, green, orange];
const names = ["Windows", "macOS", "Android", "Linux"];
const packages = ["MSI", "MSIX", "PKG", "APK", "DEB"],
  platform = [0, 0, 1, 2, 3];
const pages: Record<string, string> = {
  home: "首页",
  download: "下载中心",
  history: "版本历史",
  apk: "Android 扫码页",
};
function packageIndex(p: string) {
  if (p === "windows-amd64-msix") return 1;
  if (p.startsWith("windows-")) return 0;
  if (p.startsWith("darwin-")) return 2;
  if (p === "android") return 3;
  if (p.startsWith("linux-")) return 4;
  return -1;
}
const logos = [
  <svg viewBox="0 0 22 22" fill="#1181f9" aria-hidden="true">
    <path d="M1 4L9.5 2.8V10H1ZM11 2.6L21 1V10H11ZM1 11.5H9.5V19.2L1 18ZM11 11.5H21V21L11 19.5Z" />
  </svg>,
  <Apple />,
  <svg aria-hidden="true" viewBox="0 0 24 24" fill="#1da866">
    <path d="M1 18A11 11 0 0 1 23 18H1" />
    <path
      d="M7 10L4 5M17 10L20 5"
      stroke="#1da866"
      strokeWidth="1.6"
      strokeLinecap="round"
    />
    <g fill="white">
      <circle cx="7.5" cy="13.8" r="1.15" />
      <circle cx="16.5" cy="13.8" r="1.15" />
    </g>
  </svg>,
  <Terminal color="#c5720b" />,
];
function total(arr: number[]) {
  return arr.reduce((a, b) => a + b, 0);
}
function roll(items: Counts[], kind: string): Row[] {
  const result = new Map<string, number>();
  for (const c of items)
    if (c.Kind === kind) result.set(c.Name, (result.get(c.Name) || 0) + c.N);
  return [...result].sort((a, b) => b[1] - a[1]);
}
function Stat({
  icon,
  label,
  value,
  color,
}: {
  icon: React.ReactNode;
  label: string;
  value: string;
  color: string;
}) {
  return (
    <div className="a-stat">
      <div>
        <span style={{ color }}>{icon}</span>
        {label}
      </div>
      <b>{value}</b>
    </div>
  );
}
function Bar({
  n,
  sum,
  color = blue,
}: {
  n: number;
  sum: number;
  color?: string;
}) {
  return (
    <div className="a-bar">
      <i
        style={{ width: (sum ? (n / sum) * 100 : 0) + "%", background: color }}
      />
    </div>
  );
}
function Distribution({
  data,
  colors,
  title,
}: {
  data: Row[];
  colors: string[];
  title: string;
}) {
  let end = 0;
  const sum = total(data.map((r) => r[1]));
  const sectors = data.map(([, n], i) => {
    const start = end;
    end += sum ? (n / sum) * 100 : 0;
    return colors[i] + " " + start + "% " + end + "%";
  });
  return (
    <div className="a-dist">
      <div
        className="a-ring"
        style={{
          background: sum
            ? "conic-gradient(" + sectors.join(",") + ")"
            : "#e4eaf5",
        }}
      >
        <div>
          <b>{fmt(sum)}</b>
          {title}
        </div>
      </div>
      <div className="a-parts">
        {data.map(([label, n], i) => (
          <div key={label} title={fmt(n) + " 次"}>
            <i style={{ background: colors[i] }} />
            {label}
            <span>{pct(n, sum)}</span>
          </div>
        ))}
      </div>
    </div>
  );
}
function Breakdown({
  data,
  label,
  sum,
}: {
  data: Row[];
  label: string;
  sum: number;
}) {
  return (
    <section>
      <h2>{label}</h2>
      {!data.length && <p>所选日期内暂无记录</p>}
      {data.map(([s, n]) => (
        <div key={s} className="a-rank" title={fmt(n) + " 次浏览"}>
          <span>{s}</span>
          <Bar n={n} sum={sum} />
          <span>{pct(n, sum)}</span>
        </div>
      ))}
    </section>
  );
}
type Line = { name: string; color: string; values: number[] };
function Graph({ days, lines }: { days: string[]; lines: Line[] }) {
  const ref = useRef<HTMLDivElement>(null);
  const [w, width] = useState(500),
    [focus, point] = useState<number | null>(null);
  useEffect(() => {
    const o = new ResizeObserver((es) =>
      width(Math.max(220, es[0].contentRect.width)),
    );
    o.observe(ref.current!);
    return () => o.disconnect();
  }, []);
  const n = days.length,
    h = w < 420 ? 185 : 224,
    left = 43,
    span = w - left - 21,
    x = (i: number) => (n === 1 ? w / 2 : left + (i * span) / (n - 1));
  const max = Math.max(4, ...lines.flatMap((l) => l.values)),
    unit = 10 ** Math.floor(Math.log10(max / 4)),
    step = Math.ceil(max / 4 / unit) * unit;
  const y = (v: number) => h - 30 - ((h - 46) * v) / (step * 4),
    ticks = Math.min(n, w < 440 ? 3 : 6);
  const i = focus === null ? null : Math.min(n - 1, focus);
  return (
    <div
      className="a-chart"
      ref={ref}
      role="img"
      tabIndex={0}
      aria-label="每日趋势，可用左右方向键查看明细"
      onPointerMove={(e) =>
        point(
          Math.min(
            n - 1,
            Math.max(
              0,
              Math.round(
                ((e.clientX -
                  e.currentTarget.getBoundingClientRect().left -
                  left) /
                  span) *
                  (n - 1),
              ),
            ),
          ),
        )
      }
      onPointerLeave={() => point(null)}
      onFocus={() => point(n - 1)}
      onBlur={() => point(null)}
      onKeyDown={(e) => {
        if (e.key === "ArrowLeft" || e.key === "ArrowRight")
          point(
            Math.max(
              0,
              Math.min(n - 1, (i ?? n - 1) + (e.key === "ArrowLeft" ? -1 : 1)),
            ),
          );
        if (e.key === "Escape") point(null);
      }}
    >
      <svg
        width="100%"
        style={{ height: h }}
        aria-hidden="true"
        fontSize="12"
        fill="#526580"
      >
        {[0, 1, 2, 3, 4].map((k) => (
          <g key={k}>
            <path
              d={"M" + left + " " + y(step * k) + "H" + (w - 15)}
              stroke="#d3dfee"
              strokeDasharray={k ? "5 4" : undefined}
            />
            <text x={left - 6} y={y(step * k) + 4} textAnchor="end">
              {step * k >= 10000 ? (step * k) / 1000 + "k" : step * k}
            </text>
          </g>
        ))}
        {Array.from({ length: ticks }, (_, j) => {
          const idx = Math.round((j * (n - 1)) / Math.max(1, ticks - 1));
          return (
            <text key={idx} x={x(idx)} y={h - 5} textAnchor="middle">
              {days[idx].slice(5).replace("-", "/")}
            </text>
          );
        })}
        {lines.map(({ color, values }, j) => {
          let d = "M" + x(0) + " " + y(values[0]);
          for (let k = 1; k < n; k++) {
            const mid = (x(k - 1) + x(k)) / 2;
            d +=
              " C" +
              mid +
              " " +
              y(values[k - 1]) +
              " " +
              mid +
              " " +
              y(values[k]) +
              " " +
              x(k) +
              " " +
              y(values[k]);
          }
          return (
            <g key={j}>
              <defs>
                <linearGradient id={"a-fill" + j} x2="0" y2="1">
                  <stop stopColor={color} stopOpacity={j ? 0.08 : 0.19} />
                  <stop offset="1" stopColor={color} stopOpacity=".01" />
                </linearGradient>
              </defs>
              <path
                d={
                  d +
                  " L" +
                  x(n - 1) +
                  " " +
                  y(0) +
                  " L" +
                  x(0) +
                  " " +
                  y(0) +
                  " Z"
                }
                fill={"url(#a-fill" + j + ")"}
              />
              <path d={d} fill="none" stroke={color} strokeWidth="2.6" />
              {values.map((v, k) =>
                k === i || k === n - 1 || k % Math.ceil(n / 6) === 0 ? (
                  <circle
                    key={k}
                    cx={x(k)}
                    cy={y(v)}
                    r="3"
                    strokeWidth="2"
                    stroke={color}
                    fill="white"
                  />
                ) : null,
              )}
            </g>
          );
        })}
        {i !== null && (
          <line x1={x(i)} x2={x(i)} y1="6" y2={y(0)} stroke="#91a5c8" />
        )}
      </svg>
      {i !== null && (
        <div
          className="a-tip"
          style={x(i) > w / 2 ? { right: w - x(i) + 5 } : { left: x(i) + 5 }}
        >
          {days[i]}
          {lines.map((l) => (
            <div key={l.name}>
              {l.name}　{fmt(l.values[i])}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
function saveCsv(name: string, rows: (string | number)[][]) {
  const text = rows
    .map((row) =>
      row
        .map(
          (v) =>
            '"' +
            String(v)
              .replace(/^[=+@-]/, "'$&")
              .replaceAll('"', '""') +
            '"',
        )
        .join(","),
    )
    .join("\r\n");
  const a = document.createElement("a");
  a.href = URL.createObjectURL(
    new Blob(["\ufeff", text], { type: "text/csv;charset=utf-8" }),
  );
  a.download = name + ".csv";
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 5000);
}
export default function Analytics({
  request,
  history,
}: {
  request: (action: string, data: unknown, signal?: AbortSignal) => Promise<Report | null>;
  history: string[];
}) {
  const [down, tab] = useState(false),
    [preset, setPreset] = useState(30),
    [range, period] = useState(() => [dateAt(-29), dateAt(0)]),
    [v, version] = useState(""),
    [p, filter] = useState(-1),
    [snapshot, setSnapshot] = useState<{
      key: string;
      data: Report;
      updated: string;
    }>(),
    [failure, fail] = useState<{ key: string; message: string }>(),
    [refresh, reload] = useState(0);
  const picker = useRef<HTMLDialogElement>(null),
    help = useRef<HTMLDialogElement>(null);
  const [from, to] = range;
  // A new range renders before effects run. Never index old file counts by new dates.
  const key = from + "/" + to;
  const data = snapshot?.key === key ? snapshot.data : null;
  const updated = snapshot?.key === key ? snapshot.updated : "";
  const error = failure?.key === key ? failure.message : "";
  useEffect(() => {
    let live = true;
    let pending: AbortController | undefined;
    let timer: number | undefined;
    async function load() {
      window.clearTimeout(timer);
      if (document.hidden || pending || !live) return;
      if (preset && to !== dateAt(0)) {
        period([dateAt(1 - preset), dateAt(0)]);
        return;
      }
      const controller = new AbortController();
      pending = controller;
      const timeout = window.setTimeout(() => controller.abort(), 15000);
      try {
        const report = await request("analytics", { From: from, To: to }, controller.signal);
        if (live && report) {
          setSnapshot({
            key,
            data: report,
            updated: new Date(Date.now() + 28800000).toISOString().slice(11, 19),
          });
          fail(undefined);
        }
      } catch (e) {
        if (live) fail({
          key,
          message: controller.signal.aborted ? "请求超时" : (e as Error).message || "加载失败",
        });
      } finally {
        window.clearTimeout(timeout);
        pending = undefined;
        if (live && !document.hidden) timer = window.setTimeout(load, 5000);
      }
    }
    void load();
    document.addEventListener("visibilitychange", load);
    window.addEventListener("pageshow", load);
    return () => {
      live = false;
      window.clearTimeout(timer);
      pending?.abort();
      document.removeEventListener("visibilitychange", load);
      window.removeEventListener("pageshow", load);
    };
  }, [from, to, preset, refresh, down]);
  const days = Array.from(
    { length: Math.round((Date.parse(to) - Date.parse(from)) / day) + 1 },
    (_, i) => iso(Date.parse(from) + day * i),
  );
  const items = data?.Counts || [],
    files = items.filter((c) => c.Kind === "file" && packageIndex(c.Name) >= 0);
  const versions = Array.from(
    new Set([...history, ...files.map((c) => c.Version), v].filter(Boolean)),
  ).sort((a, b) => b.localeCompare(a, undefined, { numeric: true }));
  const byDate = new Map(days.map((s) => [s, Array<number>(5).fill(0)]));
  for (const c of files)
    if (!v || c.Version === v) byDate.get(c.Day)![packageIndex(c.Name)] += c.N;
  const counts = packages.map((_, j) =>
    total(days.map((s) => byDate.get(s)![j])),
  );
  const forOS = (arr: number[], i: number) =>
    total(arr.filter((_, j) => i < 0 || platform[j] === i));
  const os: Row[] = names.map((name, i) => [name, forOS(counts, i)]);
  const pvDays = days.map((s) =>
      total(
        items.filter((c) => c.Kind === "page" && c.Day === s).map((c) => c.N),
      ),
    ),
    pv = total(pvDays),
    downloads = total(counts);
  const uvDays = days.map((s) => data?.Daily[s] || 0);
  const lines = down
    ? [
        {
          name: names[p] || "全部平台",
          color: colors[p] || blue,
          values: days.map((d) => forOS(byDate.get(d)!, p)),
        },
      ]
    : [
        { name: "访客数", color: blue, values: uvDays },
        { name: "浏览量", color: purple, values: pvDays },
      ];
  const agg = (k: string) => roll(items, k),
    pageCounts = agg("page"),
    devices: Row[] = ["电脑", "手机", "平板及其他"].map((s) => [
      s,
      agg("device").find((r) => r[0] === s)?.[1] || 0,
    ]);
  const avg = data?.Visitors ? (data.Views / data.Visitors).toFixed(2) : "—";
  const fileHead = ["平台", "安装包", "下载次数", "下载占比"],
    pageHead = ["页面", "浏览量", "访客数", "浏览占比"];
  function exportReport() {
    if (!data) return;
    const title = (down ? "下载统计" : "网站访问") + "_" + from + "_" + to;
    saveCsv(
      title,
      down
        ? [
            [title, v || "全部版本", "有效跳转次数"],
            fileHead,
            ...packages.map((s, j) => [
              names[platform[j]],
              s,
              counts[j],
              pct(counts[j], downloads),
            ]),
            [],
            ["日期", ...packages, "合计"],
            ...days.map((s) => [s, ...byDate.get(s)!, total(byDate.get(s)!)]),
          ]
        : [
            [title, "访客指标仅含主动同意的浏览器"],
            [
              "访客数",
              "浏览量",
              "人均浏览页数",
              "下载页访客",
              "回访访客",
              "下载转化率",
            ],
            [
              data.Visitors,
              pv,
              avg,
              data.Pages.download || 0,
              data.Returning,
              pct(data.Converted, data.Landing),
            ],
            [],
            ["日期", "当日访客数", "浏览量"],
            ...days.map((d, i) => [d, uvDays[i], pvDays[i]]),
            [],
            pageHead,
            ...pageCounts.map(([s, n]) => [
              pages[s],
              n,
              data.Pages[s] || 0,
              pct(n, pv),
            ]),
            [],
            ["来源", "浏览量"],
            ...agg("source"),
            [],
            ["设备", "浏览量"],
            ...devices,
            [],
            ["系统", "浏览量"],
            ...agg("os"),
            [],
            ["浏览器", "浏览量"],
            ...agg("browser"),
          ],
    );
  }
  return (
    <div className="analytics">
      <div className="a-top">
        <h1>数据统计</h1>
        <button aria-label="刷新统计" onClick={() => reload(refresh + 1)}>
          <RefreshCw />
        </button>
        <button onClick={() => help.current?.showModal()}>
          <CircleHelp />
          统计口径
        </button>
        <button className="a-primary" disabled={!data} onClick={exportReport}>
          <Download />
          导出 CSV
        </button>
      </div>
      <div className="a-tabs">
        {["网站访问", "下载统计"].map((s, i) => (
          <button key={s} aria-pressed={down === !!i} onClick={() => tab(!!i)}>
            {s}
          </button>
        ))}
      </div>
      <div className="a-range">
        <div>
          {[1, 7, 30].map((n) => (
            <button
              key={n}
              aria-pressed={preset === n}
              onClick={() => {
                setPreset(n);
                period([dateAt(1 - n), dateAt(0)]);
              }}
            >
              {n === 1 ? "今天" : "近" + n + "天"}
            </button>
          ))}
        </div>
        <button
          onClick={() => {
            const form = picker.current?.querySelector("form");
            form?.reset();
            if (form) form.querySelectorAll("input")[1].min = from;
            picker.current?.showModal();
          }}
        >
          <CalendarDays />
          {from.replaceAll("-", "/")}
          {from !== to && " – " + to.replaceAll("-", "/")}
          <ChevronDown />
        </button>
        {down && (
          <select
            aria-label="版本"
            value={v}
            onChange={(e) => version(e.target.value)}
          >
            <option value="">全部版本</option>
            {versions.map((s) => (
              <option key={s} value={s}>
                v{s}
              </option>
            ))}
          </select>
        )}
      </div>
      {updated && (
        <div className="a-hint">上次更新 {updated}（北京时间） · 每 5 秒自动刷新</div>
      )}
      {error && (
        <p role="alert">统计刷新失败，{error}。{data && "已保留上次结果。"}将自动重试。</p>
      )}
      {!data ? (
        !error && <p role="status">正在加载统计…</p>
      ) : (
        <>
          {data.Lost > 0 && (
            <p role="alert">
              服务本次启动以来有 {data.Lost} 条统计记录未保存，数据可能不完整。
            </p>
          )}
          <section className={"a-stats " + (down ? "a-five" : "")}>
            {down ? (
              <>
                <Stat
                  icon={<Download />}
                  color={blue}
                  label="总下载次数"
                  value={fmt(downloads)}
                />
                {[0, 1, 3, 2].map((i) => (
                  <Stat
                    key={i}
                    icon={logos[i]}
                    color="#172033"
                    label={names[i]}
                    value={fmt(os[i][1])}
                  />
                ))}
              </>
            ) : (
              <>
                <Stat
                  icon={<Users />}
                  color={blue}
                  label="访客数 UV"
                  value={fmt(data.Visitors)}
                />
                <Stat
                  icon={<Eye />}
                  color={purple}
                  label="浏览量 PV"
                  value={fmt(pv)}
                />
                <Stat
                  icon={<Layers />}
                  color="#0dab75"
                  label="人均浏览页数"
                  value={avg}
                />
                <Stat
                  icon={<Download />}
                  color="#e98511"
                  label="下载页访客"
                  value={fmt(data.Pages.download || 0)}
                />
              </>
            )}
          </section>
          <div className="a-hint">
            {down
              ? "按安装包有效跳转计次，不含自动更新和商店下载。"
              : "访客指标仅统计已同意的浏览器，浏览量包含匿名访问。"}
            {(down ? !downloads : !pv) && " 所选范围暂无记录。"}
            {privacySignal && (
              <div>当前浏览器已开启隐私保护（DNT 或 GPC），本机此浏览器的访问和下载不计入统计。</div>
            )}
          </div>
          <div className="a-grid">
            <section>
              <div className="a-head">
                <h2>{down ? "下载趋势" : "访问趋势"}</h2>
                {down ? (
                  <select
                    aria-label="趋势平台"
                    value={p}
                    onChange={(e) => filter(+e.target.value)}
                  >
                    <option value="-1">全部平台</option>
                    {[0, 1, 3, 2].map((i) => (
                      <option key={i} value={i}>
                        {names[i]}
                      </option>
                    ))}
                  </select>
                ) : (
                  <div>
                    {lines.map((l) => (
                      <span key={l.name}>
                        <i style={{ background: l.color }} />
                        {l.name}
                      </span>
                    ))}
                  </div>
                )}
              </div>
              <Graph days={days} lines={lines} />
            </section>
            <section>
              <h2>{down ? "平台占比" : "设备分布"}</h2>
              <Distribution
                data={down ? os : devices}
                colors={down ? colors : [blue, green, orange]}
                title={down ? "总下载次数" : "浏览量"}
              />
            </section>
          </div>
          {down ? (
            <section className="a-pkgs">
              <h2>安装包明细</h2>
              <table>
                <thead>
                  <tr>
                    {fileHead.map((h) => (
                      <th key={h}>{h}</th>
                    ))}
                  </tr>
                </thead>
                <tbody>
                  {packages.map((s, j) => (
                    <tr key={s}>
                      <td>
                        {logos[platform[j]]} {names[platform[j]]}
                      </td>
                      <td>{s}</td>
                      <td>{fmt(counts[j])}</td>
                      <td>
                        <div>
                          {pct(counts[j], downloads)}
                          <Bar
                            n={counts[j]}
                            sum={downloads}
                            color={colors[platform[j]]}
                          />
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </section>
          ) : (
            <>
              <div className="a-grid a-bottom">
                <section>
                  <h2>热门页面</h2>
                  <table>
                    <thead>
                      <tr>
                        {pageHead.map((h) => (
                          <th key={h}>{h}</th>
                        ))}
                      </tr>
                    </thead>
                    <tbody>
                      {pageCounts.map(([s, n]) => (
                        <tr key={s}>
                          <td>{pages[s]}</td>
                          <td>{fmt(n)}</td>
                          <td>{fmt(data.Pages[s] || 0)}</td>
                          <td>{pct(n, pv)}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                  {!pv && <p>所选日期内暂无记录</p>}
                </section>
                <Breakdown data={agg("source")} label="访问来源" sum={pv} />
                <Breakdown data={agg("os")} label="操作系统" sum={pv} />
                <Breakdown data={agg("browser")} label="浏览器" sum={pv} />
              </div>
              <section className="a-stats">
                <Stat
                  label="最近 5 分钟活跃"
                  value={fmt(data.Active)}
                  color={blue}
                  icon={null}
                />
                <Stat
                  label="新访客"
                  value={fmt(data.Visitors - data.Returning)}
                  color={blue}
                  icon={null}
                />
                <Stat
                  label="回访访客"
                  value={fmt(data.Returning)}
                  color={blue}
                  icon={null}
                />
                <Stat
                  label="下载转化率"
                  value={pct(data.Converted, data.Landing)}
                  color={blue}
                  icon={null}
                />
              </section>
            </>
          )}
        </>
      )}
      <dialog ref={picker}>
        <form
          key={from + to}
          onSubmit={(e) => {
            e.preventDefault();
            const fd = new FormData(e.currentTarget),
              start = String(fd.get("start")),
              end = String(fd.get("end"));
            if (start > end) {
              e.currentTarget.querySelectorAll("input")[1].min = start;
              e.currentTarget.reportValidity();
              return;
            }
            setPreset(0);
            period([start, end]);
            picker.current?.close();
          }}
        >
          <h2>选择日期</h2>
          <p>最近 90 天 · 北京时间</p>
          <label>
            开始日期
            <input
              type="date"
              required
              name="start"
              min={dateAt(-89)}
              max={dateAt(0)}
              defaultValue={from}
              onChange={(e) => {
                e.target.form!.querySelectorAll("input")[1].min =
                  e.target.value || dateAt(-89);
              }}
            />
          </label>
          <label>
            结束日期
            <input
              type="date"
              required
              name="end"
              min={dateAt(-89)}
              max={dateAt(0)}
              defaultValue={to}
            />
          </label>
          <div className="a-actions">
            <button
              type="button"
              onClick={() => {
                picker.current?.close();
                picker.current?.querySelector("form")?.reset();
              }}
            >
              取消
            </button>
            <button className="a-primary">应用</button>
          </div>
        </form>
      </dialog>
      <dialog ref={help}>
        <h2>统计口径</h2>
        <p>
          按北京时间汇总最近 90
          天，从功能上线开始累计。忽略已识别的爬虫、预取和开启 DNT 或 GPC
          的请求。
        </p>
        {down ? (
          <>
            <p>
              官网成功跳转到安装包地址计一次，重复下载分别计次。无法判断下载是否完成或是否安装。
            </p>
            <p>
              扫码打开页面、微信引导、自动更新、商店及直接访问存储地址均不计入。Windows
              包含 MSI 和 MSIX。
            </p>
            <p>
              版本筛选影响整页。趋势图的平台选择只影响折线，导出包含所选版本的全部平台。
            </p>
          </>
        ) : (
          <>
            <p>
              浏览量统计公开页面请求，包括刷新。访问来源根据入口和来源域名分类，扫码入口包括直接打开的
              APK 引导页。设备、系统和浏览器根据请求头估算。
            </p>
            <p>
              访客数按同意统计的浏览器在所选时段内去重。跨设备、清除或到期后可能重复。人均浏览页数仅用同意样本的浏览量计算。下载页访客只统计下载中心，扫码页另列。
            </p>
            <p>
              活跃为当前最近 5
              分钟访问页面的访客。统计页可见时每 5 秒自动刷新。回访指所选日期之前有访问记录。下载转化率为访问下载中心或扫码页后发起下载的访客占这两个页面去重访客的比例，均限所选时段。
            </p>
          </>
        )}
        <button className="a-primary" onClick={() => help.current?.close()}>
          知道了
        </button>
      </dialog>
    </div>
  );
}
