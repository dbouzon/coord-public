
# Copyright © 2026 Denis Bouzon
# SPDX-License-Identifier: AGPL-3.0-only
"""Admission CNET avec un descripteur supérieur à FD_SETSIZE."""
import socket
import threading
import unittest

import coord_net as net


class Descripteurs(unittest.TestCase):
    def test_admission_descripteur_eleve(self):
        try:
            import fcntl
        except ImportError:
            self.skipTest("fcntl indisponible")
        a, b = socket.socketpair()
        try:
            try:
                fd = fcntl.fcntl(b.fileno(), fcntl.F_DUPFD, 1100)
            except OSError as exc:
                self.skipTest("limite de descripteurs insuffisante : %s" % exc)
            b.close()
            b = socket.socket(fileno=fd)
            adresse = "coord://connecteur/demo"
            jeton = bytes(range(32))
            erreurs = []

            def servir():
                try:
                    net.servir_echange(b, adresse,
                        {"m": net.secret_derive(jeton, adresse)},
                        lambda t: (b'{"status":"ACCEPTED"}', None))
                except EOFError:
                    pass
                except Exception as exc:
                    erreurs.append(exc)
                finally:
                    b.close()

            fil = threading.Thread(target=servir)
            fil.start()
            try:
                a.settimeout(3)
                a.sendall(net.encoder_preambule("m", net.secret_derive(jeton, adresse),
                                               adresse, [net.CAP_ADMISSION]))
                self.assertEqual(len(net.lire_accord(a)), 16)
            finally:
                a.close()
                fil.join(4)
            self.assertFalse(fil.is_alive())
            self.assertEqual(erreurs, [])
        finally:
            a.close()
            b.close()


if __name__ == "__main__":
    unittest.main()
