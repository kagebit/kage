// Sidebar of /docs/ (EN) and /es/docs/ (ES). Labels carry their Spanish translation.
const page = (slug, en, es) => ({ label: en, translations: { es }, slug: slug ? `docs/${slug}` : 'docs' });

export const sidebar = [
  {
    label: 'Start', translations: { es: 'Empezar' },
    items: [
      page('', 'Overview', 'Introducción'),
      page('install', 'Install', 'Instalación'),
      page('quickstart', 'Quickstart', 'Primeros pasos'),
    ],
  },
  {
    label: 'Use', translations: { es: 'Uso' },
    items: [
      page('configuration', 'Configuration', 'Configuración'),
      page('rules', 'Rules R1–R10', 'Reglas R1–R10'),
      page('guard', 'Guard and Telegram', 'Guardián y Telegram'),
      page('firewall', 'Firewall', 'Firewall'),
      page('exposure', 'Exposure (pulse)', 'Exposición (pulse)'),
    ],
  },
  {
    label: 'Reference', translations: { es: 'Referencia' },
    items: [
      page('reference/kagectl', 'kagectl', 'kagectl'),
      page('reference/json', 'JSON output', 'Salida JSON'),
    ],
  },
  {
    label: 'Help', translations: { es: 'Ayuda' },
    items: [
      page('security', 'Security', 'Seguridad'),
      page('troubleshooting', 'Troubleshooting', 'Solución de problemas'),
      page('faq', 'FAQ', 'Preguntas frecuentes'),
      page('changelog', 'Changelog', 'Cambios'),
    ],
  },
  {
    label: 'Policies', translations: { es: 'Políticas' },
    items: [
      page('legal/privacy', 'Privacy', 'Privacidad'),
      page('legal/terms', 'Terms and license', 'Términos y licencia'),
      page('legal/trademarks', 'Trademarks', 'Marcas'),
      page('legal/third-party', 'Third-party notices', 'Avisos de terceros'),
      page('legal/cookies', 'Cookies and storage', 'Cookies y almacenamiento'),
    ],
  },
];
