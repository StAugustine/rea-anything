import Link from "next/link";
import { MapGrid } from "@/components/MapGrid";
import { ProductWindow } from "@/components/ProductWindow";
import { HomeScene } from "@/components/hero-scene/HomeScene";
import { Header, SiteNav } from "@/components/Site";
import { SiteFooter } from "@/components/SiteFooter";
import { Uploader } from "@/components/Uploader";
import { formatBytes, retentionText } from "@/lib/format";
import { loadFormats, loadJob, loadPublic } from "@/lib/server-api";
import styles from "./home.module.css";

export const dynamic = "force-dynamic";

const galleryLimit = 12;
const typicalTime = "2–10 分钟";

export default async function Home() {
  const [gallery, support] = await Promise.all([loadPublic(galleryLimit), loadFormats()]);
  const sample = gallery[0];
  const shown = sample ? await loadJob(sample.id, false) : undefined;
  const analysed = support.formats.filter((format) => format.support !== "unsupported").length;
  const keeps = retentionText(support.uploadTtlSeconds);
  const facts = [
    analysed > 0 ? `${analysed} 种格式` : "",
    support.maxUploadBytes > 0 ? `最大 ${formatBytes(support.maxUploadBytes)}` : "",
    `通常 ${typicalTime}`,
    `原始文件 ${keeps}删除`,
  ].filter((part) => part !== "");
  const stats = [
    { label: "格式", value: analysed > 0 ? `${analysed} 种` : "多种", text: "Android、iOS、Windows、macOS、Linux 的安装包与程序" },
    { label: "耗时", value: typicalTime, text: "约 20 个节点；小包两三分钟，大型原生程序约十分钟" },
    { label: "留存", value: support.uploadTtlSeconds > 0 ? keeps : "到期", text: "原始文件自动销毁，仅本人与沙箱可见" },
    { label: "隐私", value: "入库前", text: "自动隐去密钥、令牌、邮箱与手机号" },
  ];
  return (
    <HomeScene className={`${styles.page} ${styles.scene}`}>
      <Header>
        <SiteNav />
      </Header>

      <section className={styles.hero} data-scene="hero" data-scene-drag>
        <h1 className={styles.title}>
          <span className={styles.titleLine}>每个应用，</span>
          <span className={styles.titleLine}>
            都是一张<span className={styles.titleAccent}>地图</span>。
          </span>
        </h1>
        <p className={styles.lead}>拖入安装包，看清架构、外联与权限。</p>
        <div className={styles.heroActions}>
          <a className={styles.primary} href="#upload">
            选择安装包
          </a>
          {sample ? (
            <Link className={styles.secondary} href={`/jobs/${sample.id}/report`}>
              查看公开示例
            </Link>
          ) : null}
        </div>
        <span className={styles.heroFacts}>
          {facts.join(" · ")} ·{" "}
          <Link className={styles.tapLink} href="/formats">
            支持的格式
          </Link>
        </span>
        <span className={styles.heroHint} aria-hidden="true">
          <span className={styles.heroHintLine} />
          拖动星球 · 点击任意处发出扫描脉冲
        </span>
      </section>

      {shown && shown.findings.length > 0 ? (
        <section className={styles.showcase} aria-label="示例" data-scene="showcase" data-reveal>
          <ProductWindow job={shown} />
        </section>
      ) : null}

      <section className={styles.band} aria-label="数字" data-scene="stats">
        <dl className={styles.stats} data-reveal>
          {stats.map((stat) => (
            <div key={stat.label} className={styles.stat} data-spotlight>
              <dt>
                <span className={styles.statLabel}>{stat.label}</span>
                <span className={styles.statValue}>{stat.value}</span>
              </dt>
              <dd>{stat.text}</dd>
            </div>
          ))}
        </dl>
      </section>

      <section id="how" className={styles.block} data-scene="how">
        <h2 className={styles.heading} data-reveal>
          每个发现，
          <br />
          都带着出处。
        </h2>
        <div className={styles.features}>
          <div className={styles.feature} data-reveal data-spotlight>
            <div className={`${styles.featureArt} ${styles.featureCode}`} aria-hidden="true">
              <span className={styles.featureDim}>OrientationProvider#getRequiredSensors</span>
              <span>return Collections.singletonList(1);</span>
              <span className={styles.featureResult}>→ 只用加速度计</span>
            </div>
            <h3 className={styles.featureTitle}>定位到类与方法</h3>
            <p className={styles.featureText}>每个节点都标明了具体的类、文件或检查项，方便直接核对。</p>
          </div>
          <div className={styles.feature} data-reveal data-spotlight>
            <div className={`${styles.featureArt} ${styles.featureChips}`} aria-hidden="true">
              <span className={styles.featureChip}>
                <span className={styles.featureDot} />
                单 Activity 结构<span className={styles.featureDim}>实证</span>
              </span>
              <span className={`${styles.featureChip} ${styles.featureChipInferred}`}>
                <span className={`${styles.featureDot} ${styles.featureDotInferred}`} />
                WAKE_LOCK 疑未用<span className={styles.featureDim}>推断</span>
              </span>
            </div>
            <h3 className={styles.featureTitle}>区分实证与推断</h3>
            <p className={styles.featureText}>实线来自代码直出，虚线由线索综合推断，可能存在误差。</p>
          </div>
          <div className={styles.feature} data-reveal data-spotlight>
            <div className={`${styles.featureArt} ${styles.featureCode}`} aria-hidden="true">
              <span>
                api_key = &quot;<span className={styles.featureMask}>[redacted:secret-value]</span>&quot;
              </span>
              <span>
                auth = &quot;Bearer <span className={styles.featureMask}>[redacted:bearer-token]</span>&quot;
              </span>
              <span className={styles.featureDim}>sha256 fbe2fa19… 保留</span>
            </div>
            <h3 className={styles.featureTitle}>入库前脱敏</h3>
            <p className={styles.featureText}>服务端入库前自动隐去密钥、证书与隐私信息，网络地址原样保留（未命中规则的除外）。</p>
          </div>
          <div className={styles.feature} data-reveal data-spotlight>
            <div className={`${styles.featureArt} ${styles.featureChips}`} aria-hidden="true">
              <span className={styles.featureSwitch}>
                <span className={styles.featureSwitchOn}>仅自己</span>
                <span>公开</span>
              </span>
            </div>
            <h3 className={styles.featureTitle}>默认私有</h3>
            <p className={styles.featureText}>是否公开由你决定；即便公开也仅展示报告与图谱，原始文件永不对外分发。</p>
          </div>
        </div>
      </section>

      <section id="upload" className={styles.block} data-scene="upload">
        <h2 className={styles.heading} data-reveal>
          拖入应用，
          <br />
          生成图谱。
        </h2>
        <div className={styles.uploadCard} data-scene-quiet data-reveal>
          <Uploader />
        </div>
      </section>

      <section id="maps" className={`${styles.block} ${styles.gallery}`} data-scene="maps">
        <div className={`${styles.sectionHead} ${styles.galleryHead}`} data-reveal>
          <h2 className={styles.sectionTitle}>最近公开的地图</h2>
          <Link className={styles.tapLink} href="/maps">
            搜索全部公开地图 →
          </Link>
        </div>
        <MapGrid items={gallery}>
          <div className={styles.slot}>
            <span className={styles.slotTitle}>公开你的应用地图</span>
            <span className={styles.slotText}>分析完成后，在报告页切换为「公开」即可展示在这里。</span>
          </div>
        </MapGrid>
      </section>

      <SiteFooter />
    </HomeScene>
  );
}
