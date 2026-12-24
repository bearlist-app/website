import React, { useId, useState } from "react";
import { ExternalLink, PencilLine, Undo2 } from "lucide-react";
import type { Row } from "./main";
import { platformLabel } from "./ReleaseUpload";
import "./review.css";

export type Job = {
  ID: string;
  State: string;
  Created: number;
  Error: string;
  RejectedAt?: number;
  RejectionReason?: string;
  Files: { Item: Row }[];
};
type Props = {
  history: Row[];
  jobs: Job[];
  run: (act: string, data: unknown, message: string) => Promise<void>;
  edit: (row: Row) => void;
  time: (at: number) => string;
};
const states: Record<string, string> = {
  draft: "待审核",
  rejected: "已拒绝",
  published: "已发布",
  uploading: "待校验",
  failed: "失败",
};
const order = [
  "windows-amd64",
  "windows-amd64-msix",
  "darwin-arm64",
  "darwin-amd64",
  "linux-amd64",
  "linux-arm64",
  "android",
  "ios",
];

function Platforms({
  rows,
  children,
}: {
  rows: Row[];
  children: (r: Row) => React.ReactNode;
}) {
  const id = useId();
  const sorted = [...rows].sort(
    (a, b) => order.indexOf(a.Platform) - order.indexOf(b.Platform),
  );
  const [selected, pick] = useState("");
  const current = sorted.find((r) => r.Platform === selected) ?? sorted[0];
  const tabId = (r: Row) => id + "-" + r.Platform;
  return (
    <>
      <div
        className="platform-tabs"
        role="tablist"
        aria-label={"v" + current.Version + " 适用平台"}
      >
        {sorted.map((r, i) => (
          <button
            key={r.Platform}
            role="tab"
            id={tabId(r)}
            aria-selected={r === current}
            tabIndex={r === current ? 0 : -1}
            aria-controls={id}
            onClick={() => pick(r.Platform)}
            onKeyDown={(e) => {
              const n = sorted.length;
              const indices: Record<string, number> = {
                ArrowRight: (i + 1) % n,
                ArrowLeft: (i + n - 1) % n,
                Home: 0,
                End: n - 1,
              };
              if (!Object.hasOwn(indices, e.key)) return;
              e.preventDefault();
              const next = sorted[indices[e.key]];
              pick(next.Platform);
              document.getElementById(tabId(next))?.focus();
            }}
          >
            {platformLabel(r.Platform)}{r.Signed?.UnsignedMSIX && "（未签名）"}
          </button>
        ))}
      </div>
      <div
        role="tabpanel"
        id={id}
        aria-labelledby={tabId(current)}
        tabIndex={0}
      >
        {children(current)}
      </div>
    </>
  );
}

function TaskReview({
  job,
  run,
  time,
}: { job: Job } & Pick<Props, "run" | "time">) {
  const [rejecting, reject] = useState(false);
  const [reason, change] = useState("");
  const rows = job.Files.map((f) => f.Item);
  const version = "v" + rows[0].Version;
  const platforms = rows.map((r) => platformLabel(r.Platform)).join("、");
  const draft = job.State === "draft";
  return (
    <details className="review-card" open={draft || undefined}>
      <summary>
        <strong>{version}</strong>
        <span className={"phase " + job.State}>
          {states[job.State] || job.State}
        </span>
        <span>{rows.length} 个平台</span>
        {job.Created > 0 && <time>{time(job.Created)}</time>}
      </summary>
      {job.RejectionReason && (
        <div className="reject-note">
          <b>拒绝原因</b>　{job.RejectionReason}
          {!!job.RejectedAt && <small>{time(job.RejectedAt)}</small>}
        </div>
      )}
      {job.Error && <div className="reject-note">{job.Error}</div>}
      <Platforms rows={rows}>
        {(r) => (
          <>
            <strong>{r.Title}</strong>
            <small>
              构建 {r.Build} · {r.Name || r.Store}
            </small>
            <dl>
              <dt>本次更新</dt>
              <dd>
                <ul>
                  {r.Changes.map((c, i) => (
                    <li key={i}>{c}</li>
                  ))}
                </ul>
              </dd>
              <dt>功能清单</dt>
              <dd>{r.Features.join("、")}</dd>
              {r.Compatibility && (
                <>
                  <dt>兼容性</dt>
                  <dd>{r.Compatibility}</dd>
                </>
              )}
              {r.Hash && (
                <>
                  <dt>SHA-256</dt>
                  <dd>
                    <code>{r.Hash}</code>
                  </dd>
                </>
              )}
            </dl>
          </>
        )}
      </Platforms>
      <small className="task-id">任务编号　{job.ID}</small>
      {draft &&
        (rejecting ? (
          <form
            className="reject-form"
            onSubmit={(e) => {
              e.preventDefault();
              if (reason.trim())
                run(
                  "reject",
                  { ID: job.ID, Reason: reason.trim() },
                  version + " 整批草稿已拒绝",
                );
            }}
          >
            <label>
              拒绝原因
              <textarea
                autoFocus
                required
                maxLength={500}
                value={reason}
                onChange={(e) => change(e.target.value)}
                placeholder="请填写需要修改的内容（最多 500 字）"
              />
            </label>
            <small>
              将拒绝 {version} 的全部平台（{platforms}
              ）。拒绝后需修改并重新提交。
            </small>
            <div className="review-actions">
              <button
                type="button"
                onClick={() => {
                  reject(false);
                  change("");
                }}
              >
                取消
              </button>
              <button
                className="btn danger"
                type="submit"
                disabled={!reason.trim()}
              >
                确认拒绝全部平台（{rows.length}）
              </button>
            </div>
          </form>
        ) : (
          <div className="review-actions">
            <button className="danger" onClick={() => reject(true)}>
              拒绝草稿
            </button>
            <button
              className="btn"
              onClick={() =>
                confirm(
                  "确认一次发布 " + version + " 的全部平台？\n" + platforms,
                ) && run("publish", { ID: job.ID }, "整批发布成功")
              }
            >
              确认发布全部平台（{rows.length}）
            </button>
          </div>
        ))}
    </details>
  );
}

export default function VersionReview({
  history,
  jobs,
  run,
  edit,
  time,
}: Props) {
  const versions = new Map<string, Row[]>();
  for (const row of history) {
    if (!versions.has(row.Version)) versions.set(row.Version, []);
    versions.get(row.Version)!.push(row);
  }
  const tasks = jobs.filter((j) => j.Files?.length);
  const drafts = tasks.filter((j) => j.State === "draft");
  const others = tasks.filter((j) => j.State !== "draft");
  const renderTask = (job: Job) => (
    <TaskReview key={job.ID} job={job} run={run} time={time} />
  );
  return (
    <div className="version-review">
      {!!drafts.length && (
        <>
          <h2>
            待审核草稿 <span>{drafts.length}</span>
          </h2>
          {drafts.map(renderTask)}
        </>
      )}
      <h2>
        版本记录 <span>{versions.size}</span>
      </h2>
      {!versions.size && <p className="notice">暂无已发布版本。</p>}
      {[...versions].map(([version, rows]) => (
        <section
          key={version}
          className="review-card"
          aria-label={"版本 " + version}
        >
          <header>
            <strong>v{version}</strong>
            <span>{rows.length} 个平台</span>
          </header>
          <Platforms rows={rows}>
            {(r) => (
              <div className="record-row">
                <div>
                  <strong>{r.Title}</strong>
                  <small>
                    <span
                      className={
                        "phase " + (r.Reason ? "withdrawn" : "published")
                      }
                    >
                      {r.Reason ? "已撤回" : "已发布"}
                    </span>
                    {time(r.At)} · 构建 {r.Build}
                  </small>
                  {r.Reason && <small>撤回原因　{r.Reason}</small>}
                </div>
                <div className="review-actions">
                  <a
                    target="_blank"
                    rel="noopener"
                    href={"/history?id=" + r.ID}
                  >
                    <ExternalLink />
                    查看
                  </a>
                  <button onClick={() => edit(r)}>
                    <PencilLine />
                    编辑说明
                  </button>
                  {!r.Reason && (
                    <button
                      className="danger"
                      onClick={() => {
                        const Reason = prompt(
                          "确认撤回 " +
                            platformLabel(r.Platform) +
                            " " +
                            r.Version +
                            "？请输入原因",
                        )?.trim();
                        if (Reason)
                          run("withdraw", { ID: r.ID, Reason }, "已撤回");
                      }}
                    >
                      <Undo2 />
                      撤回
                    </button>
                  )}
                </div>
              </div>
            )}
          </Platforms>
        </section>
      ))}
      {!!others.length && (
        <>
          <h2>
            发布任务 <span>{others.length}</span>
          </h2>
          {others.map(renderTask)}
        </>
      )}
    </div>
  );
}
