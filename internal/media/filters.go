package media

// CPUTonemapFilter wandelt HDR (PQ/HLG, BT.2020) per Prozessor in SDR (BT.709).
// Wird von Vorschau und Wiedergabe gemeinsam genutzt.
const CPUTonemapFilter = "zscale=t=linear:npl=100,format=gbrpf32le,zscale=p=bt709,tonemap=tonemap=hable:desat=0,zscale=t=bt709:m=bt709:r=tv,format=yuv420p"
