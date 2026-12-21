import type { Locale } from './config';

export interface DocsStrings {
  pageTitle: string;
  metaDesc: string;
  heading: string;
  lead: string;
  onThisPage: string;
  tocInstall: string;
  tocGettingStarted: string;
  tocCommands: string;
  tocSecurity: string;
  tocControlPlane: string;
  tocAgents: string;
  rawLlms: string;
  releaseLink: string;
  langNotice: string;
}

const DOCS_STRINGS: Record<Locale, DocsStrings> = {
  en: {
    pageTitle: 'Documentation',
    metaDesc: 'Complete documentation for vmx: universal Linux and Home Manager install, vmx init, CLI reference, security model, and multi-provider control plane.',
    heading: 'Documentation',
    lead: 'Run CI workflows from GitHub, GitLab, Gitea/Forgejo, and Bitbucket on your own Linux machine inside disposable Cloud Hypervisor microVMs with ~2s cold boot, 100% rootless networking, Docker Engine preinstalled, and 3-layer actor enforcement.',
    onThisPage: 'On this page',
    tocInstall: 'Install',
    tocGettingStarted: 'Getting Started',
    tocCommands: 'CLI Reference',
    tocSecurity: 'Security & Isolation',
    tocControlPlane: 'Control Plane & Team Mode',
    tocAgents: 'For AI Agents (llms.txt)',
    rawLlms: 'Raw llms.txt',
    releaseLink: 'Release',
    langNotice: '',
  },
  'zh-cn': {
    pageTitle: '文档',
    metaDesc: 'vmx 完整技术文档：通用 Linux 与 Home Manager 安装、vmx init、CLI 命令参考、安全隔离模型与多平台控制平面。',
    heading: '技术文档',
    lead: '在自己的 Linux 机器上通过一次性 Cloud Hypervisor 微虚拟机运行 GitHub、GitLab、Gitea/Forgejo 与 Bitbucket CI 任务：约 2 秒冷启动、100% 无 root 网络隔离、预装 Docker Engine 与三层身份校验。',
    onThisPage: '本页目录',
    tocInstall: '安装指南',
    tocGettingStarted: '快速开始',
    tocCommands: 'CLI 命令参考',
    tocSecurity: '安全与隔离模型',
    tocControlPlane: '控制平面与团队模式',
    tocAgents: 'AI Agent 指南 (llms.txt)',
    rawLlms: '原始 llms.txt',
    releaseLink: '发布版本',
    langNotice: '导航与概览已本地化为简体中文；详细 CLI 参数与技术参考保持英文原文以保证与最新版本严格一致。',
  },
  'pt-br': {
    pageTitle: 'Documentacao',
    metaDesc: 'Documentacao completa do vmx: instalacao universal Linux e Home Manager, vmx init, referencia CLI, modelo de seguranca e control plane multi-provider.',
    heading: 'Documentacao',
    lead: 'Execute pipelines do GitHub, GitLab, Gitea/Forgejo e Bitbucket na sua propria maquina Linux dentro de microVMs descartaveis com Cloud Hypervisor: boot em ~2s, rede 100% rootless, Docker Engine nativo e isolamento de autor em 3 camadas.',
    onThisPage: 'Nesta pagina',
    tocInstall: 'Instalacao',
    tocGettingStarted: 'Inicio Rapido',
    tocCommands: 'Referencia CLI',
    tocSecurity: 'Seguranca e Isolamento',
    tocControlPlane: 'Control Plane e Times',
    tocAgents: 'Para Agentes de IA (llms.txt)',
    rawLlms: 'Abrir llms.txt',
    releaseLink: 'Release',
    langNotice: 'Navegacao e resumo localizados em Portugues; a referencia tecnica detalhada de comandos e flags permanece em ingles para manter fidelidade total a cada release.',
  },
  ja: {
    pageTitle: 'ドキュメント',
    metaDesc: 'vmx 完全ドキュメント: 汎用LinuxおよびHome Manager導入、vmx init、CLIリファレンス、セキュリティモデル、マルチプロバイダコントロールプレーン。',
    heading: 'ドキュメント',
    lead: 'GitHub・GitLab・Gitea/Forgejo・BitbucketのCIワークフローを自分のLinuxマシン上の使い捨てCloud HypervisorマイクロVMで実行。約2秒起動、完全ルートレス、Docker標準搭載、3層アクター検証を備えます。',
    onThisPage: 'このページの目次',
    tocInstall: 'インストール',
    tocGettingStarted: 'クイックスタート',
    tocCommands: 'CLI リファレンス',
    tocSecurity: 'セキュリティと隔離',
    tocControlPlane: 'コントロールプレーン',
    tocAgents: 'AI エージェント向け (llms.txt)',
    rawLlms: 'Raw llms.txt',
    releaseLink: 'リリース',
    langNotice: 'ナビゲーションと概要は日本語化されています。詳細なCLIフラグと技術リファレンスは最新リリースとの厳密な整合性のため英語原文を掲載しています。',
  },
};

export function getDocsStrings(locale: Locale): DocsStrings {
  return DOCS_STRINGS[locale] ?? DOCS_STRINGS.en;
}
