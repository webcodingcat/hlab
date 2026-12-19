package qemu

// MinVersion is the lowest QEMU hlab supports (mapped-ram). The .deb
// depends on qemu-system-x86 (>= 1:MinVersion); the start check refuses
// below it.
const MinVersion = "9.0"
