import { defineComponent, h } from 'vue'

// Names document intent matches from the SF Giant 1.3 catalogue. The web paths
// are drawn for LabPanel on a 24-unit grid, independent of the SwiftUI artwork.
function symbol(name, lines, solid = '') {
  return defineComponent({
    name: 'Symbol-' + name.replaceAll('.', '-'),
    props: { size: { type: [Number, String], default: 16 } },
    setup(props) {
      return () => h('svg', {
        viewBox:'0 0 24 24', width: props.size, height: props.size,
        class: 'lab-symbol', 'data-symbol': name, focusable: 'false', 'aria-hidden': 'true',
        fill: 'none', stroke: 'currentColor', 'stroke-width': 1.95,
        'stroke-linejoin': 'round', 'stroke-linecap': 'round',
      }, [
        lines && h('path', { d: lines }),
        solid && h('path', { d: solid, fill: 'currentColor', stroke: 'none', 'fill-rule': 'evenodd' }),
      ])
    },
  })
}

const ring = 'M21.5 12a9.5 9.5 0 1 1-19 0a9.5 9.5 0 1 1 19 0Z'
const page = 'M6.8 2.4H14l5.8 5.8V19a2.6 2.6 0 0 1-2.6 2.6H6.8A2.6 2.6 0 0 1 4.2 19V5a2.6 2.6 0 0 1 2.6-2.6ZM13.6 2.8v4a1.9 1.9 0 0 0 1.9 1.9h3.9'
const chip = 'M8 4.7h8A3.3 3.3 0 0 1 19.3 8v8a3.3 3.3 0 0 1-3.3 3.3H8A3.3 3.3 0 0 1 4.7 16V8A3.3 3.3 0 0 1 8 4.7ZM9 2v2.4M15 2v2.4M9 19.6V22m6-2.4V22M2 9h2.4M2 15h2.4m15.2-6H22m-2.4 6H22'

// Workspaces and instrumentation
export const ExperimentBoard = symbol('rectangle.split.top.and.bottom.pair',
  'M5.8 3.4h12.4a3.1 3.1 0 0 1 3.1 3.1v11a3.1 3.1 0 0 1-3.1 3.1H5.8a3.1 3.1 0 0 1-3.1-3.1v-11a3.1 3.1 0 0 1 3.1-3.1ZM3 9h18m-11 0v11',
  'M5.2 5.55h1.65V7.2H5.2Z')
export const ServerRack = symbol('server.rack',
  'M5 3.2h14a2.2 2.2 0 0 1 2.2 2.2v2.8a2.2 2.2 0 0 1-2.2 2.2H5a2.2 2.2 0 0 1-2.2-2.2V5.4A2.2 2.2 0 0 1 5 3.2ZM5 13.6h14a2.2 2.2 0 0 1 2.2 2.2v2.8a2.2 2.2 0 0 1-2.2 2.2H5a2.2 2.2 0 0 1-2.2-2.2v-2.8A2.2 2.2 0 0 1 5 13.6ZM6.3 6.8H11m-4.7 10.4H11',
  'M18.6 6.8a1.3 1.3 0 1 1-2.6 0 1.3 1.3 0 1 1 2.6 0ZM18.6 17.2a1.3 1.3 0 1 1-2.6 0 1.3 1.3 0 1 1 2.6 0Z')
export const Cpu = symbol('cpu', chip + 'M9.1 9.1h5.8v5.8H9.1Z')
export const Gpu = symbol('gpu',
  'M1.7 4H4v15.7M4 6.2h15.6q2.1 0 2.1 2.1v6.5q0 2.1-2.1 2.1H4M8.2 17v2.3h7.2V17M15.9 9.8v3.6m2.7-3.6v3.6',
  'M13.5 11.55a3.65 3.65 0 1 1-7.3 0 3.65 3.65 0 1 1 7.3 0Zm-1.85 0a1.8 1.8 0 1 0-3.6 0 1.8 1.8 0 1 0 3.6 0Z')
export const VideoMemory = symbol('memorychip.on.cpu',
  chip + 'M8.4 10.2h7.2m-7.2 3.6h7.2')
export const MemoryStick = symbol('memorychip',
  'M4.2 5.7h15.6a2.1 2.1 0 0 1 2.1 2.1V16H2.1V7.8a2.1 2.1 0 0 1 2.1-2.1ZM5 16v2.4m3.5-2.4v2.4m7-2.4v2.4M19 16v2.4',
  'M5.1 9h3.1v4H5.1ZM10.45 9h3.1v4h-3.1ZM15.8 9h3.1v4h-3.1Z')
export const HardDrive = symbol('internaldrive',
  'M2.3 14.8 5 6.2q.5-1.6 2.4-1.6h9.2q1.9 0 2.4 1.6l2.7 8.6M5.4 12.9h13.2a3.3 3.3 0 0 1 0 6.6H5.4a3.3 3.3 0 0 1 0-6.6Zm1.1 3.3h3.4',
  'M18.8 16.2a1.2 1.2 0 1 1-2.4 0 1.2 1.2 0 1 1 2.4 0Z')
export const Box = symbol('cube',
  'm10.9 2.9-7 4q-1 .6-1 1.8v6.6q0 1.2 1 1.8l7 4q1.1.6 2.2 0l7-4q1-.6 1-1.8V8.7q0-1.2-1-1.8l-7-4q-1.1-.6-2.2 0ZM3.4 7.7l8.6 4.9 8.6-4.9M12 12.6v8.6')
export const Layers = symbol('square.stack.3d.up',
  'm2.3 7.5 9.7-5 9.7 5-9.7 5-9.7-5Zm0 4.6 9.7 5 9.7-5M2.3 16.7l9.7 5 9.7-5')
export const Settings = symbol('gearshape',
  'M10 2.2h4l.6 2.3 1.9.8 2.1-1.1 2.8 2.9-1.2 2.1.8 1.9 1.3.4v2.7l-2.1.7-.8 1.8.9 1.8-2.8 2.5-2-1.1-1.6.6-.5 1.5h-3.3l-.7-2.1-1.7-.7-2 1-2.7-2.8 1.1-2-.7-1.9-1.7-.5V9.8l2.2-.7.8-1.7-1-1.8L6.5 3l2 1.1 1-.4Z M15.65 12a3.65 3.65 0 1 1-7.3 0 3.65 3.65 0 1 1 7.3 0Z')
export const Flask = symbol('flask',
  'M8 2.4h8m-6.8.2v6.1l-6.1 9.6c-1.1 1.8.1 3.3 2.1 3.3h13.6c2 0 3.2-1.5 2.1-3.3l-6.1-9.6V2.6M7 12.4c3.2-1.8 6.9 2 10.2.4')
export const Activity = symbol('waveform.path.ecg','M1.6 12.5h5.2l3.1-9 4.2 17 3.1-8h5.2')
export const Cable = symbol('cable.connector',
  'M3.5 2.3v3m4.5-3v3m-6 0h8v3a4 4 0 0 1-8 0ZM6 12.3v3a6 6 0 0 0 12 0v-3M15.8 2.3v3m4.5-3v3m-6.3 0h8v3a4 4 0 0 1-8 0Z')
export const Network = symbol('chart.network',
  'M15.2 12a3.2 3.2 0 1 1-6.4 0 3.2 3.2 0 1 1 6.4 0ZM11.8 1.8a2.35 2.35 0 1 1 0 4.7 2.35 2.35 0 1 1 0-4.7ZM4.5 15.7a2.5 2.5 0 1 1 0 5 2.5 2.5 0 1 1 0-5ZM19.5 15.7a2.5 2.5 0 1 1 0 5 2.5 2.5 0 1 1 0-5ZM12 6.5v2.3m-2.5 5.3-3 2.6m8-2.6 3.1 2.6')
export const Gauge = symbol('speedometer',
  'M4.3 18.8A9.8 9.8 0 1 1 19.7 18.8H4.3ZM12 14.6l4.9-5.2M5.5 12.7h.8M8 8.5l.5.6M12 7v.8M18 12.7h.7',
  'M13.8 14.6a1.8 1.8 0 1 1-3.6 0 1.8 1.8 0 1 1 3.6 0Z')
export const Fan = symbol('fan',
  'M21.8 12a9.8 9.8 0 1 1-19.6 0 9.8 9.8 0 1 1 19.6 0Z',
  'M11 12C5 6 12 3 14.5 5.9Q15 6.6 13 11C19 5 21 12 18.1 14.5Q17.4 15 13 13C19 19 12 21 9.5 18.1Q9 17.4 11 13C5 19 3 12 5.9 9.5Q6.6 9 11 12Z')
export const Thermometer = symbol('thermometer',
  'M14.4 12.3V5.1a2.9 2.9 0 1 0-5.8 0v7.2a5 5 0 1 0 5.8 0ZM11.5 9.5v7m6.5-11h2.4M18 9h1.3',
  'M13.7 16.5a2.2 2.2 0 1 1-4.4 0 2.2 2.2 0 1 1 4.4 0Z')
export const Zap = symbol('bolt','M13.6 1.9 4.1 13.6h6.7L10 22.1 20 10h-7.4Z')

// Navigation, disclosure and sorting
export const Menu = symbol('line.3.horizontal','M3.3 5.5h17.4M3.3 12h17.4M3.3 18.5h17.4')
export const Search = symbol('magnifyingglass','M17.6 10.2a7.4 7.4 0 1 1-14.8 0 7.4 7.4 0 1 1 14.8 0ZM15.6 15.6l5.7 5.7')
export const ArrowUp = symbol('arrow.up','M12 21V3M4.7 10.3 12 3l7.3 7.3')
export const ArrowDown = symbol('arrow.down','M12 3v18M4.7 13.7 12 21l7.3-7.3')
export const ArrowRight = symbol('arrow.right','M3 12h18m-7.3-7.3L21 12l-7.3 7.3')
export const ArrowLeft = symbol('arrow.left','M21 12H3m7.3-7.3L3 12l7.3 7.3')
export const ArrowUpRight = symbol('arrow.up.right','M5.2 18.8 18.8 5.2M6.9 5.2h11.9v11.9')
export const ArrowUpDown = symbol('arrow.up.arrow.down','M7.4 20.3V3.7L2.9 8.2M7.4 3.7l4.5 4.5m4.7-4.5v16.6l4.5-4.5m-4.5 4.5-4.5-4.5')
export const ChevronDown = symbol('chevron.down','M4.2 8.5 12 16l7.8-7.5')
export const ChevronUp = symbol('chevron.up','M4.2 15.5 12 8l7.8 7.5')
export const ChevronLeft = symbol('chevron.left','M15.5 4.2 8 12l7.5 7.8')
export const ChevronRight = symbol('chevron.right','M8.5 4.2 16 12l-7.5 7.8')
export const ReturnKey = symbol('return','M21 5.2v6.2a2.6 2.6 0 0 1-2.6 2.6H3m5.8-5.8L3 14l5.8 5.8')
export const Command = symbol('command',
  'M8.6 8.6H5.4a3.2 3.2 0 1 1 3.2-3.2v13.2a3.2 3.2 0 1 1-3.2-3.2h13.2a3.2 3.2 0 1 1-3.2 3.2V5.4a3.2 3.2 0 1 1 3.2 3.2Z')
export const ListFilter = symbol('line.3.horizontal.decrease','M2.3 5.8h19.4M5.6 12h12.8M9.2 18.2h5.6')
export const Sliders = symbol('slider.horizontal.3',
  'M2 5h3.6M10.4 5H22M2 12h11.6M18.4 12H22M2 19h3.6M10.4 19H22M10.4 5a2.4 2.4 0 1 1-4.8 0 2.4 2.4 0 1 1 4.8 0ZM18.4 12a2.4 2.4 0 1 1-4.8 0 2.4 2.4 0 1 1 4.8 0ZM10.4 19a2.4 2.4 0 1 1-4.8 0 2.4 2.4 0 1 1 4.8 0Z')
export const Eye = symbol('eye',
  'M1.6 12Q6 4.9 12 4.9T22.4 12Q18 19.1 12 19.1T1.6 12Z',
  'M15.3 12a3.3 3.3 0 1 1-6.6 0 3.3 3.3 0 1 1 6.6 0Z')
export const EyeOff = symbol('eye.slash',
  'M3 2.9 21 21M9.7 5.2Q17.4 3.9 22.4 12q-1.1 2-3 3.6M5.6 7.5Q3.2 9.4 1.6 12q5.9 9.6 15 6M9.3 10a3.5 3.5 0 0 0 4.7 4.7')
export const Check = symbol('checkmark','M3.6 12.2 9.2 18 20.5 5.9')
export const X = symbol('xmark','M5.1 5.1 18.9 18.9M18.9 5.1 5.1 18.9')
export const Info = symbol('info.circle',ring+'M10.6 11.2h1.7v5.5M10.6 16.7H14',
  'M13.35 7.5a1.35 1.35 0 1 1-2.7 0 1.35 1.35 0 1 1 2.7 0Z')
export const CircleCheck = symbol('checkmark.circle',ring+'M7.6 12.1l3 3.1 5.9-6.1')
export const CircleArrowUp = symbol('arrow.up.circle',ring+'M12 16.7V7.3l-4.1 4.1M12 7.3l4.1 4.1')
export const CircleAlert = symbol('exclamationmark.circle',ring+'M12 7.2v5.5',
  'M13.35 16.5a1.35 1.35 0 1 1-2.7 0 1.35 1.35 0 1 1 2.7 0Z')
export const Spinner = symbol('progress.indicator','M12 2v4M19 5l-2.8 2.8M22 12h-4m1 7-2.8-2.8M12 22v-4M5 19l2.8-2.8M2 12h4')

// Files, reporting and account actions
export const Copy = symbol('document.on.document',
  'M6.8 14.8H5a2.4 2.4 0 0 1-2.4-2.4V5a2.4 2.4 0 0 1 2.4-2.4h7.4A2.4 2.4 0 0 1 14.8 5v1.8M10 7.4h8.9a2.6 2.6 0 0 1 2.6 2.6v8.9a2.6 2.6 0 0 1-2.6 2.6H10a2.6 2.6 0 0 1-2.6-2.6V10A2.6 2.6 0 0 1 10 7.4Z')
export const FileText = symbol('document',page + 'M8.3 12h7.4M8.3 16.3h4.9')
export const CodeDocument = symbol('document.code',page + 'M9.8 12.4 7.4 15l2.4 2.6m4.4-5.2 2.4 2.6-2.4 2.6')
export const Folder = symbol('folder','M2.3 7a2.7 2.7 0 0 1 2.7-2.7h4.1l2.8 2.6H19A2.7 2.7 0 0 1 21.7 9.6v7.5a2.7 2.7 0 0 1-2.7 2.7H5a2.7 2.7 0 0 1-2.7-2.7ZM2.7 10.4h18.6')
export const Pencil = symbol('pencil','M3 20.9l1-5L16.9 3a2.7 2.7 0 0 1 3.9 3.9L7.9 19.8 3 20.9Zm11.8-15.6 3.9 3.9')
export const Hash = symbol('number','M9.7 3 6.5 21M17.5 3l-3.2 18M4 8.7h17M3 15.3h17')
export const Inbox = symbol('tray','M2.2 13.6 5.3 5.7Q5.8 4.5 7 4.5h10q1.2 0 1.7 1.2l3.1 7.9v3.7q0 2.3-2.3 2.3h-15q-2.3 0-2.3-2.3ZM2.5 13h5.8q.6 3.3 3.7 3.3t3.7-3.3h5.8')
export const Terminal = symbol('terminal',
  'M5 3.7h14a2.7 2.7 0 0 1 2.7 2.7v11.2a2.7 2.7 0 0 1-2.7 2.7H5a2.7 2.7 0 0 1-2.7-2.7V6.4A2.7 2.7 0 0 1 5 3.7ZM6.2 9l3.4 3-3.4 3m6.3.2h4.7')
export const Clock = symbol('clock',ring+'M12 6.2v6l3.6 2.2')
export const Timer = symbol('stopwatch','M20.1 13.8a8.1 8.1 0 1 1-16.2 0 8.1 8.1 0 1 1 16.2 0ZM9.3 2H14.7M12 2v3.6m6.5 2.6 1.6-1.6M12 9.6v4.2l2.7 1.8')
export const Radio = symbol('antenna.radiowaves.left.and.right',
  'M4.8 4.2a10.5 10.5 0 0 0 0 14.6M8 7.2a6.1 6.1 0 0 0 0 8.6M19.2 4.2a10.5 10.5 0 0 1 0 14.6M16 7.2a6.1 6.1 0 0 1 0 8.6M12 12v9',
  'M14.4 11.5a2.4 2.4 0 1 1-4.8 0 2.4 2.4 0 1 1 4.8 0Z')
export const Type = symbol('textformat','M2.5 7.9V5.1H15v2.8M8.75 5.1v14M5.6 19.1h6.3M14.8 10.7h7m-3.5 0v8.4M16.2 19.1h4.2')
export const ShieldUser = symbol('shield.person','M12 2.1Q6.3 4.8 3.8 5v6q0 6.7 8.2 10.8 8.2-4.1 8.2-10.8V5Q17.7 4.8 12 2.1Z',
  'M14.6 9.3a2.6 2.6 0 1 1-5.2 0 2.6 2.6 0 1 1 5.2 0ZM7.9 15.9q.2-3 4.1-3t4.1 3Z')
export const Lock = symbol('lock','M6.7 9.9h10.6a2.3 2.3 0 0 1 2.3 2.3v6.5a2.3 2.3 0 0 1-2.3 2.3H6.7a2.3 2.3 0 0 1-2.3-2.3v-6.5a2.3 2.3 0 0 1 2.3-2.3ZM7.5 9.9V7.3a4.5 4.5 0 0 1 9 0v2.6M12 14.4v2.2')
export const LogOut = symbol('rectangle.portrait.and.arrow.right','M13 7.8v-3a2 2 0 0 0-2-2H5.1a2 2 0 0 0-2 2v14.4a2 2 0 0 0 2 2H11a2 2 0 0 0 2-2v-3M8.1 12h13.1m-3.7-3.7 3.7 3.7-3.7 3.7')
export const Play = symbol('play.fill','', 'M5.3 4.7Q5.3 1.9 7.7 3.3L21 10.9Q22.9 12 21 13.1L7.7 20.7Q5.3 22.1 5.3 19.3Z')
export const Power = symbol('power','M12 2v9.5M6.5 5.4a8.8 8.8 0 1 0 11 0')
export const Download = symbol('arrow.down.to.line','M12 2.6V16m-5.3-5.1L12 16.2l5.3-5.3M3.4 20.6h17.2')
export const Refresh = symbol('arrow.clockwise','M20 8a8.8 8.8 0 1 0 .6 6.7M20.3 2.9v5.7h-5.7')
export const GitBranch = symbol('branch','M6 7.2v9.6m0-2.5c0-4.8 12 .4 12-7.1M8.6 4.7a2.6 2.6 0 1 1-5.2 0 2.6 2.6 0 1 1 5.2 0ZM8.6 19.3a2.6 2.6 0 1 1-5.2 0 2.6 2.6 0 1 1 5.2 0ZM20.6 4.7a2.6 2.6 0 1 1-5.2 0 2.6 2.6 0 1 1 5.2 0Z')
export const Commit = symbol('branch.commit','M2 12h5.7m8.6 0H22m-5.6 0a4.4 4.4 0 1 1-8.8 0 4.4 4.4 0 1 1 8.8 0Z')
