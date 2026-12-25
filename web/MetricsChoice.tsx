import React, { useState } from "react";
import "./metrics-choice.css";

export default function MetricsChoice({ page }: { page: string }) {
  const [choice, setChoice] = useState(
    () => document.cookie.match(/(?:^|; *)bear_metrics=(yes|no)(?:;|$)/)?.[1],
  );
  const [open, show] = useState(false),
    [busy, wait] = useState(false),
    [error, fail] = useState(false);
  const optedOut =
    navigator.doNotTrack === "1" ||
    (navigator as Navigator & { globalPrivacyControl?: boolean })
      .globalPrivacyControl;
  async function choose(allow: boolean) {
    wait(true);
    fail(false);
    try {
      const r = await fetch("/api/metrics-choice", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ Allow: allow, Page: page }),
      });
      if (!r.ok) throw Error();
      setChoice(allow ? "yes" : "no");
      show(false);
    } catch {
      fail(true);
    } finally {
      wait(false);
    }
  }
  return (
    <div className="metrics-choice">
      <button aria-expanded={open} onClick={() => show(!open)}>
        网站统计与隐私
      </button>
      {(open || !choice) && (
        <div>
          {optedOut ? (
            <span>已按浏览器的隐私偏好关闭网站统计。</span>
          ) : (
            <span>
              本站匿名汇总浏览和下载请求。允许后会使用 30 天的本站 Cookie
              统计去重访客和下载转化，可随时撤回。
            </span>
          )}
          {!optedOut && choice !== "yes" && (
            <button disabled={busy} onClick={() => choose(true)}>
              允许访客统计
            </button>
          )}
          {(!optedOut || choice === "yes") && (
            <button disabled={busy} onClick={() => choose(false)}>
              {choice === "yes" ? "撤回同意" : "仅匿名汇总"}
            </button>
          )}
          {open && (
            <small>
              统计按天保存 90
              天，仅记录公开页面类别、来源分类、设备、系统、浏览器类别和安装包平台、版本。允许访客统计后，还会保存随机标识的摘要和每日首次、末次访问时间，用于计算回访和近
              5 分钟活跃人数。撤回后删除本机标识，已汇总记录按期清理。拒绝时仅用
              30 天的偏好 Cookie 记住选择。统计库不保存
              IP、完整网址或原始请求头，不接入第三方统计。
            </small>
          )}
          {error && <span role="alert">偏好保存失败，请稍后重试。</span>}
        </div>
      )}
    </div>
  );
}
