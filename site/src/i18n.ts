// Every string on the page, in both languages. A test checks that both have the same shape.
// Wording follows README.md / README.es.md; facts not in them come from the code they name.
export type Lang = 'en' | 'es';

// Placeholders must not look real: until these exist, the page shows plain text instead of links.
// TODO(kagebit): set to true when github.com/kagebit/kage is public (DECISIONS.md: no remote yet).
export const REPO_PUBLIC = false;
export const REPO = 'https://github.com/kagebit/kage';
// TODO(kagebit): set to Compose City's URL once decided; null hides every link to it.
export const COMPOSE_CITY: string | null = null;
export const DOCKER_DOCS = 'https://docs.docker.com/engine/network/packet-filtering-firewalls/';

const en = {
  title: 'kage · your Docker port guardian',
  desc: 'kage reads your compose files and running containers, tells you which ports Docker opened past your firewall and how to close them.',
  skip: 'Skip to content',
  home: 'kage, home',
  nav: { label: 'Sections', rules: 'Rules', how: 'How it works', telegram: 'Telegram', install: 'Install' },
  lang: 'Language',
  cta: 'Try it in your browser',
  hero: {
    h1a: 'This compose file left ',
    h1em: 'four doors',
    h1b: ' open.',
    term: 'kage terminal output',
    tabs: 'Sessions',
    scrollHint: 'scroll in here ↓',
    scrollLabel: 'Sessions, scroll inside the terminal to play them',
    tab: { scan: 'kagectl scan', fix: 'kagectl fix', undo: 'kagectl undo', door: 'close door' },
    src: {
      scan: 'Real output · kage {version} · test compose file · hostname and paths anonymised',
      fix: 'Real output · run on a temporary copy of the same file',
      undo: 'Real output · run on a temporary copy of the same file',
      door: "From kage's tests, not run on a real machine",
    },
    kage: 'Kage, standing in the light of the open doors, reacting to the session on screen',
    doors: { label: 'The doors this compose file opens', open: '{n} of {total} doors open', hint: 'press one to close it', close: 'Close' },
  },
  rules: {
    h2: 'Ten doors kage checks',
    intro:
      'Docker publishes ports in its own firewall chain, ahead of the rules UFW manages. A line like "3306:3306" puts your database on every interface even when UFW says "deny incoming".',
    lede: 'Each finding costs points: critical {critical}, high {high}, medium {medium}, low {low}. The score starts at {start} and maps to a grade from A to F.',
    sev: { critical: 'Critical', high: 'High', medium: 'Medium', low: 'Low' },
    points: '−{n} points',
    autofix: 'kagectl fix can bind it to 127.0.0.1',
    source: 'Generated from rules/rules.yaml when this page is built, the file the scanner itself reads.',
    kage: 'Kage, whose mood follows the severity of the rule in view',
  },
  how: {
    h2: 'Why your firewall never sees it',
    p1: 'Docker publishes a port with a DNAT rule in PREROUTING. After that the packet goes through the FORWARD chain, not INPUT, and Docker adds its own accept rules there. Your INPUT rules, and UFW’s, never see it.',
    p2: 'Rules that must apply to published ports go in the DOCKER-USER chain. That is the chain kage writes to when you close a door.',
    srcLink: 'Source: Docker docs, packet filtering and firewalls',
    path: 'Path of a packet to a published port',
    hops: [
      { k: 'PREROUTING', v: 'Docker rewrites the destination to the container (DNAT).' },
      { k: 'FORWARD', v: 'The packet is routed to the container, not delivered to the host.' },
      { k: 'DOCKER-USER', v: 'Your rules go here. kage’s Close door adds its tagged rules here.' },
      { k: 'Docker’s accept rules', v: 'Docker lets it through to the container.' },
    ],
    skipped: { k: 'INPUT', v: 'UFW and your own rules live here. A published port never passes through it.' },
    scanH: 'Two ways to scan',
    live: { k: 'kagectl scan', v: 'Checks running containers and the firewall. Needs access to the Docker socket; reads the live iptables rules only with sudo.' },
    file: { k: 'kagectl scan --file compose.yml', v: 'Checks a compose file. Needs no Docker, so it runs in CI.' },
    exitH: 'Exit codes',
    exitCode: 'Code',
    exitMeaning: 'Meaning',
    exit: [
      ['0', 'Done'],
      ['1', 'Runtime error'],
      ['2', 'Usage error: unknown flag, value, argument or command'],
      ['3', 'Findings at or above --fail-on'],
    ],
    failOn: 'Without --fail-on the exit code is 0 even when there are findings. Findings in the allowlist do not count.',
    ciH: 'In CI',
    ciLabel: 'GitHub Actions step: fails the job on a high or critical finding',
    json: 'For scripts, --json follows a published schema:',
    jsonLink: 'docs/json-schema.json',
  },
  tg: {
    h2: 'Kage on your phone',
    lede: 'kage can watch Docker and message you on Telegram when a container opens a port to every interface. You use your own bot.',
    alert: 'The buttons on an alert',
    buttons: [
      { k: 'Stop', when: 'Always', v: 'docker stop on that container.' },
      { k: 'Tomorrow', when: 'Always', v: 'Silence for 24 h.' },
      { k: 'Close door', when: 'Only when the guard can change the firewall (iptables access)', v: 'Adds kage’s own tagged rules to DOCKER-USER, IPv4 only. Verified on a disposable VM (iptables-nft), not on production.' },
      { k: 'It’s intended', when: 'Only for a container started from a compose file', v: 'Adds an allowlist entry bound to that file.' },
      { k: 'Fix at the root', when: 'Only for a container started from a compose file', v: 'Shows the diff of the compose file and writes it only on a second press.' },
    ],
    tmp: 'The guard service cannot read compose files under /tmp (PrivateTmp), so those containers show as started with docker run: no It’s intended, no Fix at the root.',
    labelsNote: 'Button labels as they appear in kage’s source.',
    facts: [
      'Buttons are signed with an HMAC, work for 10 minutes, work once, and only in the one paired chat.',
      'A closed menu: nothing typed in Telegram is ever run.',
      'Nothing listens on a port. kage only makes outgoing requests to Telegram (long polling).',
      'kagectl undo reverts the last fix or closed door.',
    ],
    tested: 'Alerts, Stop, It\'s intended, Tomorrow and expired or forwarded buttons have passed a manual test with a real bot and real Docker. Close door has also passed a test on a disposable VM, run with a test tool instead of the Telegram button. Fix at the root has only run in automated tests so far.',
  },
  install: {
    h2: 'Install',
    none: 'No release is published yet, so there is no download. Build a local snapshot and install it with the script.',
    readFirst: 'is short: read it before you run it.',
    steps: [
      { k: 'Build a local snapshot (GoReleaser)', cmd: 'goreleaser release --snapshot --clean' },
      { k: 'Only scanning: installs to ~/.local/bin/kagectl', cmd: 'sh scripts/install.sh --from-dir dist' },
      { k: 'Using the guardian: root-owned /usr/local/bin/kagectl', cmd: 'sudo sh scripts/install.sh --system --from-dir dist' },
    ],
    why: 'sudo kagectl guard on refuses a binary that is not owned by root, which is why the guardian needs --system.',
    source: 'Or build from source with Go 1.27.5 or newer:',
    sourceCmd: 'go build -o kagectl ./cmd/kagectl',
    sha: 'SHA-256 limit: the script checks the archive against checksums.txt. That only catches a corrupted download, not a tampered release, because checksums.txt comes from the same place. Release signing is pending.',
    platforms: 'Platforms: linux/amd64 is tested. darwin/arm64 (and linux/arm64, darwin/amd64) are compiled, untested.',
    copy: 'Copy',
    copied: 'Copied',
    copyLabel: 'Copy command',
  },
  try: {
    h2: 'Not ready to install?',
    p: 'Compose City runs the same rules on a compose file in your browser. Nothing is uploaded.',
    link: 'Try it in your browser',
  },
  footer: {
    license: 'Code under the Apache-2.0 licence.',
    tm: 'The names “Kage” and “kagebit” and the mascot are not covered by the code licence.',
    status: 'v0.5.0 tagged locally. Not published yet.',
    source: 'Source',
    notPublic: 'not public yet',
  },
};

type Shape = typeof en;

const es: Shape = {
  title: 'kage · tu guardián de puertos Docker',
  desc: 'kage lee tus archivos compose y tus contenedores en marcha, te dice qué puertos abrió Docker saltándose tu firewall y cómo cerrarlos.',
  skip: 'Saltar al contenido',
  home: 'kage, inicio',
  nav: { label: 'Secciones', rules: 'Reglas', how: 'Cómo funciona', telegram: 'Telegram', install: 'Instalar' },
  lang: 'Idioma',
  cta: 'Pruébalo en el navegador',
  hero: {
    h1a: 'Este compose dejó ',
    h1em: 'cuatro puertas',
    h1b: ' abiertas.',
    term: 'Salida de la terminal de kage',
    tabs: 'Sesiones',
    scrollHint: 'desliza aquí dentro ↓',
    scrollLabel: 'Sesiones: desplázate dentro de la terminal para verlas',
    tab: { scan: 'kagectl scan', fix: 'kagectl fix', undo: 'kagectl undo', door: 'cerrar puerta' },
    src: {
      scan: 'Salida real · kage {version} · compose de prueba · nombre de máquina y rutas anonimizados',
      fix: 'Salida real (en inglés) · en una copia temporal del mismo archivo',
      undo: 'Salida real (en inglés) · en una copia temporal del mismo archivo',
      door: 'De los tests de kage, no ejecutado en una máquina real (salida en inglés)',
    },
    kage: 'Kage, de pie en la luz de las puertas abiertas, reaccionando a la sesión en pantalla',
    doors: { label: 'Las puertas que abre este compose', open: '{n} de {total} puertas abiertas', hint: 'pulsa una para cerrarla', close: 'Cerrar' },
  },
  rules: {
    h2: 'Diez puertas que revisa kage',
    intro:
      'Docker publica los puertos en su propia cadena del firewall, antes que las reglas que gestiona UFW. Una línea como "3306:3306" deja tu base de datos en todas las interfaces aunque UFW diga "deny incoming".',
    lede: 'Cada aviso resta puntos: crítico {critical}, alto {high}, medio {medium}, bajo {low}. La nota empieza en {start} y se traduce a una letra de la A a la F.',
    sev: { critical: 'Crítico', high: 'Alto', medium: 'Medio', low: 'Bajo' },
    points: '−{n} puntos',
    autofix: 'kagectl fix puede atarlo a 127.0.0.1',
    source: 'Generado desde rules/rules.yaml al construir esta página, el mismo archivo que lee el escáner.',
    kage: 'Kage, cuyo ánimo sigue la gravedad de la regla a la vista',
  },
  how: {
    h2: 'Por qué tu firewall no lo ve',
    p1: 'Docker publica un puerto con una regla DNAT en PREROUTING. Después el paquete pasa por la cadena FORWARD, no por INPUT, y Docker añade ahí sus propias reglas de aceptación. Tus reglas de INPUT, y las de UFW, nunca lo ven.',
    p2: 'Las reglas que deban valer para puertos publicados van en la cadena DOCKER-USER. Es la cadena en la que escribe kage cuando cierras una puerta.',
    srcLink: 'Fuente: documentación de Docker, filtrado de paquetes y firewalls',
    path: 'Camino de un paquete hacia un puerto publicado',
    hops: [
      { k: 'PREROUTING', v: 'Docker cambia el destino al contenedor (DNAT).' },
      { k: 'FORWARD', v: 'El paquete se enruta al contenedor, no se entrega al host.' },
      { k: 'DOCKER-USER', v: 'Aquí van tus reglas. Cerrar puerta añade aquí las reglas etiquetadas de kage.' },
      { k: 'Reglas de aceptación de Docker', v: 'Docker lo deja pasar al contenedor.' },
    ],
    skipped: { k: 'INPUT', v: 'Aquí viven UFW y tus reglas. Un puerto publicado nunca pasa por aquí.' },
    scanH: 'Dos formas de escanear',
    live: { k: 'kagectl scan', v: 'Revisa los contenedores en marcha y el firewall. Necesita acceso al socket de Docker; lee las reglas de iptables en vivo solo con sudo.' },
    file: { k: 'kagectl scan --file compose.yml', v: 'Revisa un compose. No necesita Docker, así que corre en CI.' },
    exitH: 'Códigos de salida',
    exitCode: 'Código',
    exitMeaning: 'Significado',
    exit: [
      ['0', 'Hecho'],
      ['1', 'Error en ejecución'],
      ['2', 'Error de uso: opción, valor, argumento o comando desconocido'],
      ['3', 'Avisos iguales o superiores a --fail-on'],
    ],
    failOn: 'Sin --fail-on, la salida es 0 aunque haya avisos. Los avisos de la allowlist no cuentan.',
    ciH: 'En CI',
    ciLabel: 'Paso de GitHub Actions: falla el job con un aviso alto o crítico',
    json: 'Para scripts, --json sigue un esquema publicado:',
    jsonLink: 'docs/json-schema.json',
  },
  tg: {
    h2: 'Kage en tu móvil',
    lede: 'kage puede vigilar Docker y escribirte por Telegram cuando un contenedor abre un puerto a todas las interfaces. Usas tu propio bot.',
    alert: 'Los botones de un aviso',
    buttons: [
      { k: 'Apagar', when: 'Siempre', v: 'docker stop sobre ese contenedor.' },
      { k: 'Mañana', when: 'Siempre', v: 'Silencio durante 24 h.' },
      { k: 'Cerrar puerta', when: 'Solo si el guardián puede cambiar el firewall (acceso a iptables)', v: 'Añade a DOCKER-USER las reglas etiquetadas de kage, solo IPv4. Verificado en una VM desechable (iptables-nft), no en producción.' },
      { k: 'Es intencionado', when: 'Solo para un contenedor arrancado desde un compose', v: 'Añade a la allowlist una entrada atada a ese archivo.' },
      { k: 'Arreglar de raíz', when: 'Solo para un contenedor arrancado desde un compose', v: 'Enseña el diff del compose y solo lo escribe con una segunda pulsación.' },
    ],
    tmp: 'El servicio del guardián no puede leer compose que estén en /tmp (PrivateTmp), así que esos contenedores salen como arrancados con docker run: sin Es intencionado ni Arreglar de raíz.',
    labelsNote: 'Etiquetas de los botones tal como aparecen en el código de kage.',
    facts: [
      'Los botones van firmados con un HMAC, duran 10 minutos, sirven una vez y solo en el chat emparejado.',
      'Un menú cerrado: nada de lo que se escriba en Telegram se ejecuta.',
      'Nada escucha en un puerto. kage solo hace peticiones salientes a Telegram (long polling).',
      'kagectl undo deshace el último arreglo o puerta cerrada.',
    ],
    tested: 'Los avisos, Apagar, Es intencionado, Mañana y los botones caducados o reenviados han pasado una prueba manual con un bot real y Docker real. Cerrar puerta además ha pasado una prueba en una máquina virtual desechable, lanzada con una herramienta de pruebas y no con el botón de Telegram. Arreglar de raíz de momento solo se ha ejecutado en tests automáticos.',
  },
  install: {
    h2: 'Instalación',
    none: 'Aún no hay versión publicada, así que no hay descarga. Compila un snapshot local e instálalo con el script.',
    readFirst: 'es corto: léelo antes de ejecutarlo.',
    steps: [
      { k: 'Compila un snapshot local (GoReleaser)', cmd: 'goreleaser release --snapshot --clean' },
      { k: 'Solo escanear: instala en ~/.local/bin/kagectl', cmd: 'sh scripts/install.sh --from-dir dist' },
      { k: 'Usar el guardián: /usr/local/bin/kagectl, de root', cmd: 'sudo sh scripts/install.sh --system --from-dir dist' },
    ],
    why: 'sudo kagectl guard on rechaza un binario que no sea de root; por eso el guardián necesita --system.',
    source: 'O compila desde el código con Go 1.27.5 o superior:',
    sourceCmd: 'go build -o kagectl ./cmd/kagectl',
    sha: 'Límite de SHA-256: el script comprueba el archivo contra checksums.txt. Eso solo detecta una descarga corrupta, no una versión manipulada, porque checksums.txt viene del mismo sitio. La firma de las versiones está pendiente.',
    platforms: 'Plataformas: linux/amd64 está probada. darwin/arm64 (y linux/arm64, darwin/amd64) compilan, sin probar.',
    copy: 'Copiar',
    copied: 'Copiado',
    copyLabel: 'Copiar comando',
  },
  try: {
    h2: '¿Aún no quieres instalar?',
    p: 'Compose City aplica las mismas reglas a un compose en tu navegador. No se sube nada.',
    link: 'Pruébalo en el navegador',
  },
  footer: {
    license: 'Código bajo licencia Apache-2.0.',
    tm: 'Los nombres «Kage» y «kagebit» y la mascota no quedan cubiertos por la licencia del código.',
    status: 'v0.5.0 etiquetado en local. Sin publicar todavía.',
    source: 'Código fuente',
    notPublic: 'aún no es público',
  },
};

export const ui: Record<Lang, Shape> = { en, es };

/** Replaces {name} placeholders. */
export const fill = (s: string, v: Record<string, string | number>) => s.replace(/\{(\w+)\}/g, (m, k) => (k in v ? String(v[k]) : m));
