# Copyright © 2026 Denis Bouzon
# SPDX-License-Identifier: AGPL-3.0-or-later
"""Session réseau réelle Go/Python (mission M-COORD-CI-NET-TCC-PY-01, #197).

Exécuté par go/internal/spike/nettccpy/interop_test.go :

  client  : python3 interop_session.py client  <port> <jeton-hex> <adresse>
  serveur : python3 interop_session.py serveur <port> <jeton-hex> <adresse>

Les deux modes négocient une session CNET v2 complète (HELLO, accord données)
puis échangent INFO et DEMANDE en TCC v0.2. Ils terminent par « OK » sur
stdout et un code de sortie nul ; toute erreur échoue (fail-closed).
"""
import json
import socket
import sys

import coord_net as net

MACHINE = "machine-a"
ADRESSE = None
JETON = None


def recu_accepte():
    return json.dumps({"status": "ACCEPTED"}, separators=(",", ":")).encode()


def mode_client(port):
    c = net.connecter("127.0.0.1", MACHINE, JETON,
                      {"adresse": ADRESSE, "port": port})
    try:
        recu = c.echanger(b"charge-info")
        if recu != b"recu-go":
            raise SystemExit("reçu INFO inattendu : %r" % recu)
        charge = json.dumps({"request_id": "r1"},
                            separators=(",", ":")).encode()
        r, retour = c.appeler(charge)
        if json.loads(r)["status"] != "ACCEPTED" or retour is None:
            raise SystemExit("appel sans retour : %r %r" % (r, retour))
        op, charge_retour = retour
        if op != net.OP_CONTRIBUTION or json.loads(charge_retour)["request_id"] != "r1":
            raise SystemExit("retour non corrélé : %r" % (retour,))
    finally:
        c.fermer()
    print("OK")


def mode_serveur(port):
    ln = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
    try:
        ln.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        ln.bind(("127.0.0.1", port))
        ln.listen(1)
        print(ln.getsockname()[1], flush=True)
        conn, _ = ln.accept()
    finally:
        ln.close()

    def traiter(t):
        if t.opcode == net.OP_DEMANDE:
            charge = json.loads(t.payload)
            retour = (net.OP_CONTRIBUTION,
                      json.dumps({"request_id": charge["request_id"],
                                  "ok": True},
                                 separators=(",", ":")).encode())
            return recu_accepte(), retour
        return b"recu-py", None

    try:
        net.servir_echange(conn, ADRESSE,
                           {MACHINE: net.secret_derive(JETON, ADRESSE)},
                           traiter)
    except (EOFError, OSError):
        pass  # le client ferme la session : fin normale
    else:
        print("OK", flush=True)
    finally:
        conn.close()


if __name__ == "__main__":
    if len(sys.argv) != 5 or sys.argv[1] not in ("client", "serveur"):
        raise SystemExit(__doc__)
    ADRESSE = sys.argv[4]
    JETON = bytes.fromhex(sys.argv[3])
    if len(JETON) != 32:
        raise SystemExit("jeton de 32 octets exigé")
    (mode_client if sys.argv[1] == "client" else mode_serveur)(int(sys.argv[2]))
