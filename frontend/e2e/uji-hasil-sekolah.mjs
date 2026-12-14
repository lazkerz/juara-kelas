// Uji peringkat per sekolah dan CSV hasil: node --experimental-strip-types e2e/uji-hasil-sekolah.mjs
import assert from 'node:assert/strict'
import { peringkatSekolah, csvHasil } from '../src/utils/hasilSekolah.ts'

const r = (rank, school_id, name, subject_id = 1, status = 'finished') => ({ rank, subject_id, name, class: 'X', school_id, school: 'S' + school_id, status, score: 100 - rank, seconds: 60 })
const rows = [r(1, 2, 'a'), r(2, 1, 'b'), r(2, 1, 'c'), r(4, 2, 'd'), r(5, 1, 'e'), r(0, 1, 'f', 1, 'in_progress'), r(1, 1, 'g', 2)]
const s = peringkatSekolah(rows)
assert.deepEqual(rows.map((x) => s.get(x)), [1, 1, 1, 2, 3, 0, 1])

const csv = csvHasil([r(1, 1, '=HYPERLINK("x")'), r(0, 1, 'Nama "Dua"; tiga', 1, 'in_progress')], new Map([[1, 'IPA']]), new Map())
assert.ok(csv.startsWith('﻿"mapel";"sekolah"'))
assert.ok(csv.includes(`"'=HYPERLINK(""x"")"`))
assert.ok(csv.includes('"Nama ""Dua""; tiga";"X";"Mengerjakan";"";""'))
console.log('uji hasil sekolah: lulus')
