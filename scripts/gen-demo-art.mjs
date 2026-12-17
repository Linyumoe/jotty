// Generates the local demo illustrations (SVG gradients / abstract scenes) into web/static/demo/.
// Run: node scripts/gen-demo-art.mjs
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const outDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../web/static/demo');
fs.mkdirSync(outDir, { recursive: true });

const grain = `
  <filter id="grain"><feTurbulence type="fractalNoise" baseFrequency="0.9" numOctaves="2" stitchTiles="stitch"/><feColorMatrix type="saturate" values="0"/><feComponentTransfer><feFuncA type="linear" slope="0.06"/></feComponentTransfer></filter>`;

const arts = {};

arts.dawn = `<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="800" viewBox="0 0 1200 800">
<defs>
  <linearGradient id="sky" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#27304f"/><stop offset=".38" stop-color="#7a5a86"/><stop offset=".62" stop-color="#f08a5d"/><stop offset=".78" stop-color="#f9c784"/></linearGradient>
  <linearGradient id="sea" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#f4b17a"/><stop offset=".35" stop-color="#7b5b7e"/><stop offset="1" stop-color="#1c2540"/></linearGradient>
  <radialGradient id="sun" cx=".5" cy=".5" r=".5"><stop offset="0" stop-color="#fff3d6"/><stop offset=".55" stop-color="#ffd08a"/><stop offset="1" stop-color="#ffb36b" stop-opacity="0"/></radialGradient>
</defs>
<rect width="1200" height="800" fill="url(#sky)"/>
<circle cx="760" cy="470" r="210" fill="url(#sun)"/>
<circle cx="760" cy="470" r="72" fill="#fff0cf"/>
<rect y="500" width="1200" height="300" fill="url(#sea)"/>
<g opacity=".55" fill="#ffe2b5">
  <rect x="700" y="528" width="120" height="5" rx="2.5"/><rect x="674" y="552" width="172" height="5" rx="2.5"/><rect x="700" y="580" width="120" height="5" rx="2.5"/><rect x="716" y="612" width="88" height="5" rx="2.5"/><rect x="686" y="650" width="148" height="5" rx="2.5"/><rect x="726" y="694" width="68" height="5" rx="2.5"/>
</g>
<g opacity=".35" fill="#120f1f"><ellipse cx="320" cy="566" rx="180" ry="8"/><ellipse cx="520" cy="610" rx="120" ry="6"/><ellipse cx="900" cy="640" rx="150" ry="6"/></g>
<path d="M0 560 Q120 535 240 558 T470 552 T700 560" fill="none" stroke="#fff" stroke-opacity=".18" stroke-width="3"/>
<rect width="1200" height="800" filter="url(#grain)" opacity=".6"/>
</svg>`;

arts.ocean = `<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="800" viewBox="0 0 1200 800">
<defs>
  <linearGradient id="sky" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#bfe3e0"/><stop offset=".6" stop-color="#e8f4ee"/><stop offset="1" stop-color="#f7e7c6"/></linearGradient>
  <linearGradient id="w1" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#2a9d8f"/><stop offset="1" stop-color="#115e6e"/></linearGradient>
  <linearGradient id="w2" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#3fb8a6"/><stop offset="1" stop-color="#1d7a86"/></linearGradient>
</defs>
<rect width="1200" height="800" fill="url(#sky)"/>
<circle cx="300" cy="180" r="74" fill="#fff6dd" opacity=".9"/>
<g fill="#ffffff" opacity=".55"><ellipse cx="760" cy="150" rx="120" ry="24"/><ellipse cx="840" cy="136" rx="70" ry="22"/><ellipse cx="520" cy="230" rx="90" ry="16"/></g>
<rect y="330" width="1200" height="470" fill="url(#w1)"/>
<path d="M0 360 C 150 320 300 400 450 360 S 750 320 900 360 S 1150 400 1200 360 L1200 470 L0 470 Z" fill="url(#w2)"/>
<path d="M0 440 C 180 400 340 480 520 440 S 860 400 1040 440 S 1180 460 1200 450 L1200 580 L0 580 Z" fill="#0d4f63" opacity=".75"/>
<path d="M0 540 C 200 490 380 590 600 540 S 980 490 1200 540 L1200 800 L0 800 Z" fill="#0a3f55"/>
<g stroke="#d9f7ee" stroke-width="4" fill="none" opacity=".55" stroke-linecap="round">
  <path d="M120 396 q30 -16 60 0 t60 0"/><path d="M700 376 q26 -14 52 0 t52 0"/><path d="M240 500 q32 -18 64 0 t64 0"/><path d="M860 486 q30 -16 60 0 t60 0"/><path d="M420 630 q36 -20 72 0 t72 0"/><path d="M900 668 q34 -18 68 0 t68 0"/>
</g>
<g fill="#12303d"><path d="M980 700 l38 -92 12 0 34 92 -28 -12 -14 34 -14 -34z" opacity=".9"/><ellipse cx="990" cy="716" rx="56" ry="10" opacity=".35"/></g>
<rect width="1200" height="800" filter="url(#grain)" opacity=".7"/>
</svg>`;

arts.forest = `<svg xmlns="http://www.w3.org/2000/svg" width="900" height="1200" viewBox="0 0 900 1200">
<defs>
  <linearGradient id="bg" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#d7ecc9"/><stop offset=".45" stop-color="#8dbf8f"/><stop offset="1" stop-color="#1f4d3a"/></linearGradient>
  <linearGradient id="beam" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#fff8d8" stop-opacity=".75"/><stop offset="1" stop-color="#fff8d8" stop-opacity="0"/></linearGradient>
  <linearGradient id="stream" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#d9f2ec"/><stop offset="1" stop-color="#6fb3b8"/></linearGradient>
</defs>
<rect width="900" height="1200" fill="url(#bg)"/>
<circle cx="640" cy="210" r="150" fill="#f7f2c8" opacity=".55"/>
<polygon points="640,80 520,1200 820,1200" fill="url(#beam)"/>
<g fill="#2f6b4f" opacity=".85">
  <path d="M0 520 L90 300 L180 520 Z"/><path d="M110 560 L220 270 L330 560 Z"/><path d="M590 520 L700 250 L810 520 Z"/><path d="M690 580 L820 310 L900 560 L900 620 Z"/>
</g>
<g fill="#1f5541">
  <path d="M0 700 L120 420 L240 700 Z"/><path d="M170 740 L310 400 L450 740 Z"/><path d="M500 700 L650 380 L800 700 Z"/><path d="M700 760 L830 470 L900 620 L900 780 Z"/>
</g>
<path d="M0 760 C 160 700 260 800 420 760 S 700 720 900 780 L900 1200 L0 1200 Z" fill="#17453a"/>
<path d="M0 880 C 200 820 380 920 560 880 S 800 840 900 880 L900 1200 L0 1200 Z" fill="#10382f"/>
<path d="M420 1200 C 360 1040 520 960 470 860 C 440 800 520 760 520 720 C 540 790 600 820 560 900 C 520 980 620 1080 580 1200 Z" fill="url(#stream)" opacity=".9"/>
<g fill="#0b2a24"><path d="M120 1130 L170 940 L220 1130 Z"/><path d="M650 1140 L700 960 L750 1140 Z"/></g>
<g fill="#eaf7e0" opacity=".55"><circle cx="500" cy="640" r="5"/><circle cx="560" cy="590" r="3.5"/><circle cx="430" cy="690" r="3"/><circle cx="610" cy="700" r="4"/></g>
<rect width="900" height="1200" filter="url(#grain)" opacity=".6"/>
</svg>`;

arts.mountain = `<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="800" viewBox="0 0 1200 800">
<defs>
  <linearGradient id="sky" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#1d3b5c"/><stop offset=".55" stop-color="#6d9dc5"/><stop offset="1" stop-color="#e8d7c3"/></linearGradient>
  <linearGradient id="m1" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#7da0bd"/><stop offset="1" stop-color="#3c5b78"/></linearGradient>
  <linearGradient id="m2" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#537a99"/><stop offset="1" stop-color="#223a54"/></linearGradient>
  <linearGradient id="m3" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#2d4966"/><stop offset="1" stop-color="#12243a"/></linearGradient>
</defs>
<rect width="1200" height="800" fill="url(#sky)"/>
<circle cx="880" cy="170" r="62" fill="#f8ecd2" opacity=".9"/>
<g fill="#fff" opacity=".3"><ellipse cx="280" cy="160" rx="160" ry="22"/><ellipse cx="380" cy="180" rx="120" ry="18"/><ellipse cx="900" cy="240" rx="180" ry="20"/></g>
<path d="M0 520 L170 330 L300 470 L430 280 L590 500 L700 380 L830 520 L960 360 L1100 500 L1200 420 L1200 800 L0 800 Z" fill="url(#m1)"/>
<g fill="#f4f7fb" opacity=".85"><path d="M430 280 L470 350 L440 342 L420 372 L400 344 L370 350 Z"/><path d="M960 360 L990 414 L962 406 L946 430 L922 408 L896 412 Z"/></g>
<path d="M0 640 L150 500 L280 620 L400 470 L540 650 L660 530 L790 660 L920 520 L1060 650 L1200 560 L1200 800 L0 800 Z" fill="url(#m2)" opacity=".92"/>
<path d="M0 800 L0 690 L140 620 L290 720 L430 600 L580 750 L720 660 L860 760 L1000 660 L1140 740 L1200 690 L1200 800 Z" fill="url(#m3)"/>
<g fill="#fff" opacity=".25"><ellipse cx="300" cy="560" rx="240" ry="26"/><ellipse cx="840" cy="600" rx="280" ry="30"/></g>
<rect width="1200" height="800" filter="url(#grain)" opacity=".6"/>
</svg>`;

arts.coffee = `<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="900" viewBox="0 0 1200 900">
<defs>
  <radialGradient id="bg" cx=".5" cy=".4" r=".8"><stop offset="0" stop-color="#f4e2ca"/><stop offset="1" stop-color="#c99a6b"/></radialGradient>
  <radialGradient id="crema" cx=".5" cy=".5" r=".5"><stop offset="0" stop-color="#e9c49a"/><stop offset=".55" stop-color="#b77e4b"/><stop offset="1" stop-color="#5d3418"/></radialGradient>
  <linearGradient id="cup" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#fffaf2"/><stop offset="1" stop-color="#e2d2bd"/></linearGradient>
</defs>
<rect width="1200" height="900" fill="url(#bg)"/>
<ellipse cx="560" cy="520" rx="360" ry="330" fill="#8f5e3a" opacity=".18"/>
<circle cx="560" cy="470" r="290" fill="url(#cup)"/>
<circle cx="560" cy="470" r="236" fill="#d8c3a8"/>
<circle cx="560" cy="470" r="214" fill="url(#crema)"/>
<g fill="none" stroke="#f5dfc2" stroke-linecap="round" opacity=".85">
  <path d="M420 470 C 470 400 620 410 650 470 C 680 530 560 560 500 520 C 450 486 500 440 560 446" stroke-width="16"/>
  <path d="M470 500 C 520 530 610 520 630 470" stroke-width="9" opacity=".6"/>
</g>
<g transform="translate(880 620) rotate(-24)"><rect x="0" y="0" width="300" height="26" rx="13" fill="#d9dde2"/><rect x="0" y="0" width="300" height="10" rx="5" fill="#f3f5f7" opacity=".8"/><ellipse cx="304" cy="13" rx="26" ry="20" fill="#cfd4da"/></g>
<g fill="#4a2a17"><ellipse cx="190" cy="690" rx="30" ry="20" transform="rotate(-25 190 690)"/><ellipse cx="250" cy="760" rx="30" ry="20" transform="rotate(20 250 760)"/><ellipse cx="150" cy="780" rx="28" ry="18" transform="rotate(40 150 780)"/></g>
<g fill="#fff" opacity=".35"><path d="M760 250 q40 -50 80 0 q-40 30 -80 0z"/><path d="M840 320 q28 -36 56 0 q-28 22 -56 0z"/></g>
<rect width="1200" height="900" filter="url(#grain)" opacity=".7"/>
</svg>`;

arts.dusk = `<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="800" viewBox="0 0 1200 800">
<defs>
  <linearGradient id="sky" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#2b1b4d"/><stop offset=".4" stop-color="#a04d6e"/><stop offset=".72" stop-color="#ef8a5b"/><stop offset="1" stop-color="#ffd08a"/></linearGradient>
  <linearGradient id="river" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#f09a6a"/><stop offset=".4" stop-color="#7a4a78"/><stop offset="1" stop-color="#241a45"/></linearGradient>
  <linearGradient id="city" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#1c1436"/><stop offset="1" stop-color="#120c24"/></linearGradient>
</defs>
<rect width="1200" height="800" fill="url(#sky)"/>
<circle cx="520" cy="430" r="86" fill="#ffe1ae"/>
<g fill="#fff" opacity=".5"><ellipse cx="260" cy="130" rx="150" ry="16"/><ellipse cx="880" cy="190" rx="190" ry="18"/><ellipse cx="640" cy="90" rx="110" ry="12"/></g>
<rect y="470" width="1200" height="330" fill="url(#river)"/>
<g fill="url(#city)">
  <rect x="0" y="380" width="86" height="180"/><rect x="90" y="330" width="64" height="230"/><rect x="160" y="410" width="100" height="150"/><rect x="270" y="360" width="70" height="200"/><rect x="350" y="430" width="120" height="130"/>
  <rect x="760" y="420" width="90" height="140"/><rect x="856" y="350" width="70" height="210"/><rect x="932" y="390" width="110" height="170"/><rect x="1050" y="320" width="80" height="240"/><rect x="1136" y="410" width="64" height="150"/>
  <polygon points="652,560 652,330 668,300 684,330 684,560"/>
</g>
<g fill="#ffd98a" opacity=".85">
  <rect x="20" y="410" width="8" height="10"/><rect x="44" y="440" width="8" height="10"/><rect x="108" y="360" width="8" height="10"/><rect x="122" y="400" width="8" height="10"/><rect x="190" y="440" width="8" height="10"/><rect x="240" y="460" width="8" height="10"/><rect x="290" y="390" width="8" height="10"/><rect x="310" y="430" width="8" height="10"/><rect x="380" y="460" width="8" height="10"/><rect x="430" y="480" width="8" height="10"/>
  <rect x="880" y="380" width="8" height="10"/><rect x="900" y="420" width="8" height="10"/><rect x="960" y="420" width="8" height="10"/><rect x="1000" y="460" width="8" height="10"/><rect x="1070" y="350" width="8" height="10"/><rect x="1096" y="390" width="8" height="10"/><rect x="1158" y="440" width="8" height="10"/><rect x="1180" y="480" width="8" height="10"/>
</g>
<g opacity=".5" fill="#ffcf8f"><rect x="510" y="520" width="20" height="120" rx="10" opacity=".5"/><rect x="480" y="560" width="80" height="8" rx="4"/><rect x="496" y="600" width="48" height="7" rx="3.5"/><rect x="470" y="650" width="100" height="7" rx="3.5"/><rect x="500" y="700" width="40" height="7" rx="3.5"/></g>
<rect width="1200" height="800" filter="url(#grain)" opacity=".6"/>
</svg>`;

arts.code = `<svg xmlns="http://www.w3.org/2000/svg" width="1400" height="900" viewBox="0 0 1400 900">
<defs>
  <linearGradient id="bg" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#0f172a"/><stop offset=".6" stop-color="#1e293b"/><stop offset="1" stop-color="#312e81"/></linearGradient>
  <radialGradient id="glow" cx=".85" cy=".15" r=".6"><stop offset="0" stop-color="#818cf8" stop-opacity=".55"/><stop offset="1" stop-color="#818cf8" stop-opacity="0"/></radialGradient>
  <linearGradient id="win" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#1f2937"/><stop offset="1" stop-color="#111827"/></linearGradient>
</defs>
<rect width="1400" height="900" fill="url(#bg)"/>
<rect width="1400" height="900" fill="url(#glow)"/>
<g opacity=".25" stroke="#64748b" stroke-width="1"><path d="M0 150 H1400 M0 300 H1400 M0 450 H1400 M0 600 H1400 M0 750 H1400 M200 0 V900 M400 0 V900 M600 0 V900 M800 0 V900 M1000 0 V900 M1200 0 V900"/></g>
<rect x="170" y="120" width="1060" height="680" rx="28" fill="#0b1220" opacity=".55"/>
<rect x="150" y="100" width="1060" height="680" rx="24" fill="url(#win)" stroke="#334155" stroke-width="2"/>
<circle cx="200" cy="150" r="11" fill="#f87171"/><circle cx="236" cy="150" r="11" fill="#fbbf24"/><circle cx="272" cy="150" r="11" fill="#34d399"/>
<rect x="150" y="184" width="1060" height="2" fill="#334155"/>
<g rx="6">
  <rect x="200" y="228" width="44" height="16" rx="8" fill="#475569"/><rect x="254" y="228" width="180" height="16" rx="8" fill="#7c3aed" opacity=".9"/><rect x="444" y="228" width="120" height="16" rx="8" fill="#38bdf8" opacity=".85"/>
  <rect x="230" y="278" width="60" height="16" rx="8" fill="#475569"/><rect x="300" y="278" width="260" height="16" rx="8" fill="#34d399" opacity=".9"/><rect x="570" y="278" width="90" height="16" rx="8" fill="#fbbf24" opacity=".85"/>
  <rect x="230" y="328" width="130" height="16" rx="8" fill="#f472b6" opacity=".9"/><rect x="370" y="328" width="300" height="16" rx="8" fill="#94a3b8" opacity=".7"/>
  <rect x="260" y="378" width="48" height="16" rx="8" fill="#475569"/><rect x="318" y="378" width="180" height="16" rx="8" fill="#38bdf8" opacity=".9"/><rect x="508" y="378" width="220" height="16" rx="8" fill="#34d399" opacity=".75"/>
  <rect x="260" y="428" width="90" height="16" rx="8" fill="#c084fc" opacity=".85"/><rect x="360" y="428" width="320" height="16" rx="8" fill="#94a3b8" opacity=".6"/>
  <rect x="230" y="478" width="160" height="16" rx="8" fill="#94a3b8" opacity=".65"/><rect x="400" y="478" width="110" height="16" rx="8" fill="#fbbf24" opacity=".85"/>
  <rect x="230" y="528" width="56" height="16" rx="8" fill="#f472b6" opacity=".85"/><rect x="296" y="528" width="240" height="16" rx="8" fill="#34d399" opacity=".8"/><rect x="546" y="528" width="80" height="16" rx="8" fill="#38bdf8" opacity=".8"/>
  <rect x="200" y="578" width="44" height="16" rx="8" fill="#475569"/><rect x="254" y="578" width="300" height="16" rx="8" fill="#c084fc" opacity=".85"/>
  <rect x="1040" y="228" width="120" height="16" rx="8" fill="#475569" opacity=".7"/><rect x="1060" y="278" width="100" height="16" rx="8" fill="#475569" opacity=".5"/>
  <rect x="1060" y="328" width="100" height="16" rx="8" fill="#475569" opacity=".45"/><rect x="1040" y="378" width="120" height="16" rx="8" fill="#475569" opacity=".4"/>
</g>
<rect x="200" y="640" width="18" height="26" fill="#e2e8f0"><animate attributeName="opacity" values="1;0;1" dur="1.2s" repeatCount="indefinite"/></rect>
<rect width="1400" height="900" filter="url(#grain)" opacity=".5"/>
</svg>`;

arts.paper = `<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="800" viewBox="0 0 1200 800">
<defs>
  <linearGradient id="desk" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#e9d5b5"/><stop offset="1" stop-color="#b98d5e"/></linearGradient>
  <linearGradient id="page" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#fffdf6"/><stop offset="1" stop-color="#f1e7d0"/></linearGradient>
  <linearGradient id="shadow" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#4a2f14" stop-opacity=".35"/><stop offset="1" stop-color="#4a2f14" stop-opacity="0"/></linearGradient>
</defs>
<rect width="1200" height="800" fill="url(#desk)"/>
<path d="M0 0 L500 0 L260 800 L0 800 Z" fill="#fff" opacity=".12"/>
<g transform="translate(260 130) rotate(-3)">
  <rect x="16" y="22" width="660" height="540" rx="8" fill="#3b2410" opacity=".25"/>
  <rect x="0" y="0" width="660" height="540" rx="8" fill="url(#page)"/>
  <line x1="90" y1="0" x2="90" y2="540" stroke="#e2a3a3" stroke-width="3" opacity=".7"/>
  <g fill="#8b7a63" opacity=".75">
    <rect x="120" y="96" width="260" height="18" rx="9"/><rect x="120" y="144" width="440" height="10" rx="5"/><rect x="120" y="170" width="400" height="10" rx="5"/><rect x="120" y="196" width="460" height="10" rx="5"/><rect x="120" y="222" width="300" height="10" rx="5"/>
    <rect x="120" y="276" width="220" height="18" rx="9"/><rect x="120" y="324" width="430" height="10" rx="5"/><rect x="120" y="350" width="380" height="10" rx="5"/><rect x="120" y="376" width="450" height="10" rx="5"/><rect x="120" y="402" width="260" height="10" rx="5"/>
    <rect x="120" y="456" width="340" height="10" rx="5"/>
  </g>
  <g fill="#b45309" opacity=".8"><circle cx="440" cy="106" r="8"/><circle cx="360" cy="286" r="8"/></g>
</g>
<g transform="translate(820 170) rotate(24)">
  <rect x="18" y="18" width="46" height="560" rx="23" fill="#2f2218" opacity=".25"/>
  <rect x="0" y="0" width="46" height="560" rx="23" fill="#3f6d7a"/>
  <rect x="0" y="0" width="46" height="90" rx="23" fill="#d8dde0"/>
  <polygon points="0,560 46,560 23,650" fill="#d6b07a"/>
  <polygon points="15,640 31,640 23,668" fill="#3a2a1c"/>
  <rect x="18" y="100" width="10" height="420" rx="5" fill="#fff" opacity=".22"/>
</g>
<g transform="translate(150 640) rotate(-14)">
  <rect x="0" y="0" width="190" height="54" rx="10" fill="#fffdf7"/>
  <rect x="10" y="12" width="170" height="30" rx="6" fill="none" stroke="#c9b795" stroke-width="2" stroke-dasharray="8 6"/>
</g>
<g fill="#2e5a34" opacity=".55"><ellipse cx="1080" cy="80" rx="100" ry="26" transform="rotate(-30 1080 80)"/><ellipse cx="1140" cy="140" rx="80" ry="20" transform="rotate(20 1140 140)"/></g>
<rect width="1200" height="800" filter="url(#grain)" opacity=".7"/>
</svg>`;

arts.autumn = `<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="800" viewBox="0 0 1200 800">
<defs>
  <linearGradient id="sky" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#fbe7c2"/><stop offset=".55" stop-color="#f6c17e"/><stop offset="1" stop-color="#d98b4a"/></linearGradient>
  <linearGradient id="ground" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#b56b34"/><stop offset="1" stop-color="#6e3d1e"/></linearGradient>
  <linearGradient id="path" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#f3d59a"/><stop offset="1" stop-color="#c99355"/></linearGradient>
</defs>
<rect width="1200" height="800" fill="url(#sky)"/>
<circle cx="880" cy="200" r="86" fill="#fff3cc" opacity=".85"/>
<g fill="#5c3a1e"><rect x="150" y="430" width="26" height="220" rx="10"/><rect x="380" y="400" width="28" height="250" rx="10"/><rect x="800" y="420" width="28" height="230" rx="10"/><rect x="1030" y="440" width="24" height="210" rx="10"/></g>
<g opacity=".92"><circle cx="163" cy="360" r="130" fill="#d9531e"/><circle cx="80" cy="410" r="80" fill="#e8782c"/><circle cx="250" cy="410" r="84" fill="#b73a1b"/><circle cx="394" cy="330" r="140" fill="#e08a2c"/><circle cx="310" cy="390" r="86" fill="#c25a22"/><circle cx="480" cy="380" r="90" fill="#f0b34a"/><circle cx="814" cy="360" r="140" fill="#c94b20"/><circle cx="720" cy="410" r="88" fill="#e79a3a"/><circle cx="900" cy="410" r="82" fill="#a8391c"/><circle cx="1042" cy="380" r="110" fill="#e2832d"/><circle cx="1120" cy="430" r="76" fill="#d0561f"/></g>
<path d="M0 560 C 240 520 400 580 600 560 S 940 530 1200 570 L1200 800 L0 800 Z" fill="url(#ground)"/>
<path d="M520 800 C 540 700 560 640 590 570 L650 570 C 640 650 680 720 730 800 Z" fill="url(#path)"/>
<g fill="#f7c96b" opacity=".9"><ellipse cx="330" cy="680" rx="26" ry="10" transform="rotate(-20 330 680)"/><ellipse cx="880" cy="650" rx="24" ry="9" transform="rotate(25 880 650)"/><ellipse cx="1010" cy="720" rx="22" ry="8" transform="rotate(-10 1010 720)"/><ellipse cx="170" cy="730" rx="24" ry="9" transform="rotate(15 170 730)"/></g>
<g fill="#f6b26b" opacity=".55"><circle cx="600" cy="250" r="4"/><circle cx="670" cy="290" r="3"/><circle cx="560" cy="310" r="3.5"/><circle cx="940" cy="280" r="4"/><circle cx="1010" cy="240" r="3"/><circle cx="120" cy="250" r="3.5"/></g>
<rect width="1200" height="800" filter="url(#grain)" opacity=".6"/>
</svg>`;

for (const [name, svg] of Object.entries(arts)) {
  const withDefs = svg.replace('<defs>', '<defs>' + grain);
  fs.writeFileSync(path.join(outDir, name + '.svg'), withDefs.trim() + '\n');
}
console.log('demo art written:', Object.keys(arts).join(', '));
