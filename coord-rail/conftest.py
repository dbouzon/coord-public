# Colle pytest propre au depot public (mission M-COORD-PUBLIC-SYNC-RAIL-01) :
# expose la racine du module et la pile TCC (preuves/) aux tests.
import os
import sys

_RACINE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, _RACINE)
sys.path.insert(0, os.path.join(os.path.dirname(_RACINE), 'preuves'))
