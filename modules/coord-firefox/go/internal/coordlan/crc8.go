// Copyright © 2026 Denis Bouzon
// SPDX-License-Identifier: AGPL-3.0-only

package coordlan

// CRC8 : detection des erreurs fortuites de transmission UNIQUEMENT.
// Constantes figees v4.2 : polynome 0x07, init 0x00, refin=false,
// refout=false, xorout=0x00, implementation bit a bit.
func CRC8(donnees []byte) byte {
	var crc byte
	for _, b := range donnees {
		crc ^= b
		for i := 0; i < 8; i++ {
			if crc&0x80 != 0 {
				crc = (crc << 1) ^ 0x07
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}
