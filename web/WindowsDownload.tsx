import React, { useRef, useState } from "react";
import { ArrowRight, ArrowUpRight, CircleHelp, Download, Info, Package, ShieldCheck, X } from "lucide-react";

// Fill in the public Product ID only after the Store listing is available.
// It is independent of the MSI catalog, update manifest and package identity.
const storeProductId: string = "";
const storeLink = /^[A-Z0-9]{12}$/.test(storeProductId)
  ? "https://apps.microsoft.com/detail/" + storeProductId
  : "";

function StoreIcon() {
  return (
    <svg aria-hidden="true" viewBox="0 0 24 24">
      <path d="M8 6a4 4 0 0 1 8 0" fill="none" stroke="#17203b" />
      <rect x="2" y="5.5" width="20" height="17" rx="3" fill="#17203b" />
      <path fill="#f25022" d="M7 9h4.6v4.6H7z" />
      <path fill="#7fba00" d="M12.4 9H17v4.6h-4.6z" />
      <path fill="#00a4ef" d="M7 14.4h4.6V19H7z" />
      <path fill="#ffb900" d="M12.4 14.4H17V19h-4.6z" />
    </svg>
  );
}

type Installer = { href: string; hash: string; size: string; compatibility: string; unsigned?: boolean };
type Options = { msi?: Installer; msix?: Installer };

export function WindowsLinks({ msi, msix, compact = false }: Options & { compact?: boolean }) {
  return <>
    {(["MSI", "MSIX"] as const).map((kind) => {
      const file = kind === "MSI" ? msi : msix;
      const style = kind === "MSI" ? "dl-primary" : "win-direct";
      return file ? (
        <a key={kind} href={file.href} className={style}
          aria-label={compact ? "下载 Windows x64 " + kind + (file.unsigned ? " 未签名" : "") : undefined}>
          <Download />{compact ? kind : "下载 " + kind + " 安装包"}
          {compact && file.unsigned && <small>未签名</small>}
        </a>
      ) : (
        <button key={kind} className="win-pending" disabled>
          {kind} · 暂未提供
        </button>
      );
    })}
  </>;
}

export function WindowsInstall({ msi, msix }: Options) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [checksums, setChecksums] = useState(false);
  function open(check: boolean) {
    setChecksums(check);
    dialog.current?.showModal();
  }
  return (
    <>
      <div className="dl-links win-links">
        <WindowsLinks msi={msi} msix={msix} />
      </div>
      {msix?.unsigned && (
        <p className="win-warning">MSIX 未签名，仅供 Windows 11 测试，无法双击安装。日常使用请下载 MSI。</p>
      )}
      <div className="dl-links win-support">
        <button aria-haspopup="dialog" onClick={() => open(false)}>
          <CircleHelp /> 安装方式怎么选？
        </button>
        <button aria-haspopup="dialog" onClick={() => open(true)}>
          <ShieldCheck /> 文件校验
        </button>
      </div>
      <div className="win-store">
        <StoreIcon /> Microsoft Store
        {storeLink ? <a href={storeLink}>前往商店 <ArrowUpRight /></a> : <span>即将上架</span>}
      </div>
      <dialog className="win-guide" ref={dialog} aria-labelledby="win-guide-title"
        onClick={(e) => { if (e.target === e.currentTarget) dialog.current?.close(); }}>
        <div>
          <h3 id="win-guide-title">
            {checksums ? "安装包校验值" : "Windows 安装方式怎么选？"}
            <button aria-label="关闭" onClick={() => dialog.current?.close()}><X /></button>
          </h3>
          {(["MSI", "MSIX"] as const).map((kind) => {
            const file = kind === "MSI" ? msi : msix;
            return (
              <section key={kind}>
                <h4>{kind === "MSI" ? <Download /> : <Package />}
                  {kind}{file?.unsigned && "（未签名）"} {checksums ? "· SHA-256" : "安装包"}
                </h4>
                {checksums ? (
                  file?.hash ? <code>{file.hash}</code> : <span>暂未提供</span>
                ) : (
                  <>
                    <p>{kind === "MSI"
                      ? "已安装 MSI 版，建议继续用 MSI 更新。安装前请从系统托盘退出小熊日程。"
                      : file?.unsigned
                        ? "未签名 MSIX 仅供 Windows 11 测试，需要管理员通过 PowerShell 安装。建议普通用户选择 MSI。"
                        : "直接下载 .msix 文件，无需打开微软商店。若系统无法验证发行者签名，请取消安装。"}</p>
                    {file?.compatibility && <p>{file.compatibility}</p>}
                    {file ? <a href={file.href}>下载 {kind} · {file.size} <ArrowRight /></a> : <span>暂未提供</span>}
                  </>
                )}
              </section>
            );
          })}
          {!checksums && <>
            <section>
              <h4><StoreIcon /> Microsoft Store</h4>
              <p>通过微软商店安装，由商店管理更新。</p>
              {storeLink ? <a href={storeLink}>前往 Microsoft Store <ArrowUpRight /></a> : <span>即将上架</span>}
            </section>
            <div className="dl-tip"><Info /> 已安装小熊日程？建议沿用原安装方式，避免重复安装。</div>
          </>}
        </div>
      </dialog>
    </>
  );
}
