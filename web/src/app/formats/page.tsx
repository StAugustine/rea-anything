import type { Metadata } from "next";
import { Footer, Header, SiteNav, siteStyles } from "@/components/Site";
import styles from "@/components/report.module.css";
import { formatBytes, kindName, supportLabel, supportNote, type Support } from "@/lib/format";
import type { FormatSupport } from "@/lib/formats";
import { loadFormats } from "@/lib/server-api";

export const metadata: Metadata = { title: "支持的格式" };
export const dynamic = "force-dynamic";

const order: readonly Support[] = ["full", "metadata", "unsupported"];

const headings: Record<Support, string> = {
  full: "可以完整分析",
  metadata: "只能分析到元数据",
  unsupported: "认得出，但还不能分析",
};

function Group({ support, formats }: { support: Support; formats: FormatSupport[] }) {
  if (formats.length === 0) return null;
  return (
    <section>
      <h2>{headings[support]}</h2>
      <table className={styles.formats}>
        <thead>
          <tr>
            <th scope="col">格式</th>
            <th scope="col">支持程度</th>
            <th scope="col">{support === "unsupported" ? "可以怎么做" : "会看什么、不看什么"}</th>
          </tr>
        </thead>
        <tbody>
          {formats.map((format) => (
            <tr key={format.kind}>
              <th scope="row">{kindName(format.kind)}</th>
              <td>{supportLabel(format.support)}</td>
              <td>{supportNote(format.kind, format.support)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}

export default async function FormatsPage() {
  const { formats, maxUploadBytes } = await loadFormats();
  return (
    <div>
      <Header>
        <SiteNav />
      </Header>
      <main className={styles.prose}>
        <h1>支持的格式</h1>
        <p>
          文件类型按内容识别，不看扩展名。所有分析都是静态的：不运行、不调试你上传的文件。
          {maxUploadBytes > 0 ? `单个文件最大 ${formatBytes(maxUploadBytes)}。` : ""}
        </p>
        {formats.length === 0 ? <p>暂时取不到格式列表，请稍后再试。</p> : null}
        {order.map((support) => (
          <Group key={support} support={support} formats={formats.filter((format) => format.support === support)} />
        ))}
        <h2>没有列出来的文件</h2>
        <p>认不出类型的文件会在上传时被拒绝，不会进入分析。用其他打包器做的安装程序可能被当成普通程序来分析，那样看到的只是安装器本身。</p>
      </main>
      <Footer width={760}>
        <span className={siteStyles.footerText}>rea anything · 仅供学习与安全研究参考</span>
      </Footer>
    </div>
  );
}
