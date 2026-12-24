import { EventEmitter } from 'node:events';
import { A0Client } from '../gateway/a0';
import { MissionClient } from './client';
import { MissionState } from './state';
import type { DernierAppel, MissionDetails, MissionNode, OpenMissionRequest, ServerStatus } from '../protocol/types';

const DETAILS_MAX = 20;

export class MissionController extends EventEmitter {
  constructor(
    private readonly client: MissionClient,
    private readonly fabriqueA0: () => A0Client,
    private readonly state: MissionState
  ) {
    super();
  }

  async openMission(request: OpenMissionRequest): Promise<void> {
    const result = await this.client.openMission(request);
    const appel: DernierAppel = {
      requestId: result.requestId ?? '',
      operation: 'mission.open',
      statut: result.indetermine ? `${result.status} (résultat indéterminé, résolu par consultation)` : result.status,
      code: result.code,
      params: { ...request }
    };
    this.state.setDernierAppel(appel);
    if (!result.ok) {
      this.emit('changed');
      throw new Error(result.error ?? `ouverture non aboutie : ${result.status}`);
    }
    this.state.setActiveMission(result.missionId ?? null);
    this.emit('changed');
  }

  async resumeMission(missionId: string): Promise<void> {
    const detail = await this.assurerDetail(missionId);
    this.state.setActiveMission(detail.id);
    this.emit('changed');
  }

  async refresh(): Promise<void> {
    let reachable = false;
    try {
      const result = await this.client.refresh();
      if (!result.ok) {
        throw new Error(result.error ?? 'refresh failed');
      }
      reachable = true;
      this.state.setServerStatus({
        reachable: true,
        version: result.carte ? `${result.carte.version} (rév. ${result.carte.revision})` : undefined
      });
      if (result.carte) {
        this.state.setCarte(result.carte);
      }
      if (result.requete) {
        // La consultation (call.state.v1) ne remplace jamais le dernier appel
        // métier : les deux sont suivis séparément.
        this.state.setConsultation({ requete: result.requete, recu: result.recu, etat: result.etat });
      }
    } catch (err) {
      this.state.setServerStatus({ reachable: false });
      this.emit('changed');
      throw err;
    }
    let a0Ok = true;
    try {
      const a0 = this.fabriqueA0();
      const { items, tronquee } = await a0.missionsAvecTroncature();
      this.state.setHistoryIncomplete(tronquee);
      this.state.setMissions(items.map((m) => ({
        id: m.mission_id,
        title: m.type_mission || m.mission_id,
        status: m.status
      })));
      const echecs: string[] = [];
      const charges = new Set<string>();
      for (const m of items.slice(0, DETAILS_MAX)) {
        try {
          const details = await this.chargerDetail(a0, m.mission_id);
          this.state.setDetailMission(details);
          charges.add(m.mission_id);
        } catch {
          // Erreur isolée par mission : la liste est conservée, le détail
          // est marqué indisponible.
          echecs.push(m.mission_id);
        }
      }
      // Détails hors préchargés : le cache est invalidé à chaque
      // actualisation pour éviter tout état périmé.
      this.state.purgerDetailsHors(charges);
      this.state.setDetailsEnEchec(echecs);
    } catch {
      // Panne de la liste elle-même (distincte d'une liste réellement vide).
      // Tous les détails en cache sont invalidés : aucun état périmé.
      a0Ok = false;
      this.state.purgerDetailsHors(new Set());
      this.state.setMissions([]);
      this.state.setDetailsEnEchec([]);
      this.state.setHistoryIncomplete(true);
    }
    this.state.setA0Atteignable(a0Ok);
    this.emit('changed');
  }

  private async chargerDetail(a0: A0Client, id: string): Promise<MissionDetails> {
    const d = await a0.detailMission(id);
    return {
      id: d.mission_id,
      status: d.status,
      type: d.type_mission,
      role: d.role,
      empreinte: d.empreinte,
      arret: d.arret,
      preuves: (d.preuves ?? []).map((p) => p.type),
      truncated: d.truncated
    };
  }

  async assurerDetail(id: string, forcer = false): Promise<MissionDetails> {
    const enCache = this.state.getDetailMission(id);
    if (enCache && !forcer) {
      return enCache;
    }
    const details = await this.chargerDetail(this.fabriqueA0(), id);
    this.state.setDetailMission(details);
    this.emit('changed');
    return details;
  }

  async consulterEtat(requestId?: string): Promise<void> {
    const cible = requestId ?? this.state.getDernierAppel()?.requestId ?? this.state.getConsultation()?.requete;
    if (!cible) {
      throw new Error('aucun request_id à consulter');
    }
    // Consultation explicite de l'état d'un appel : aucun rejeu, aucun
    // renvoi automatique de la demande.
    const result = await this.client.refresh(cible);
    if (!result.ok) {
      throw new Error(result.error ?? 'consultation échouée');
    }
    this.state.setConsultation({ requete: cible, recu: result.recu, etat: result.etat });
    this.emit('changed');
  }

  setServerStatus(status: ServerStatus): void {
    this.state.setServerStatus(status);
    this.emit('changed');
  }

  getServerStatus(): ServerStatus {
    return this.state.getServerStatus();
  }

  getActiveMission(): string | null {
    return this.state.getActiveMission();
  }

  getDetailMission(id: string): MissionDetails | undefined {
    return this.state.getDetailMission(id);
  }

  getConsultation() {
    return this.state.getConsultation();
  }

  tree(): MissionNode {
    const status = this.state.getServerStatus();
    const active = this.state.getActiveMission();
    const carte = this.state.getCarte();
    const consultation = this.state.getConsultation();
    const appel = this.state.getDernierAppel();
    return {
      kind: 'server',
      label: 'Serveur COORD',
      description: status.reachable ? (status.version ?? 'connecté') : 'hors ligne',
      children: [
        {
          kind: 'section',
          label: 'Mission active',
          description: active ?? 'aucune',
          children: []
        },
        {
          kind: 'section',
          label: 'Missions (passerelle A0, lecture seule)',
          description: !this.state.getA0Atteignable()
            ? 'liste indisponible'
            : this.state.getHistoryIncomplete() ? 'historique incomplet' : undefined,
          children: this.state.getMissions().map((m) => ({
            kind: 'mission' as const,
            label: m.title,
            description: this.state.getDetailsEnEchec().includes(m.id)
              ? `${m.id} · ${m.status} · détail indisponible`
              : `${m.id} · ${m.status}`,
            id: m.id,
            children: this.detailsEnfants(m.id)
          }))
        },
        {
          kind: 'section',
          label: 'Connecteurs (transport natif)',
          children: (carte?.connecteurs ?? []).map((c) => ({
            kind: 'item' as const,
            label: c.nom,
            description: `${c.adresse} · octet ${c.octet} · port ${c.port}`
          }))
        },
        {
          kind: 'section',
          label: 'Dernier appel métier (natif)',
          description: appel ? `${appel.operation} · ${appel.statut}${appel.code ? ` (${appel.code})` : ''}` : 'aucun',
          children: appel
            ? [
                { kind: 'item' as const, label: 'request_id', description: appel.requestId },
                { kind: 'item' as const, label: 'paramètres', description: appel.params ? JSON.stringify(appel.params) : '—' },
                { kind: 'item' as const, label: 'rejeu', description: 'désactivé : idempotence métier non garantie (contrat Lang v0.6 r2) ; privilégier la consultation ci-dessous' }
              ]
            : []
        },
        {
          kind: 'section',
          label: 'Dernière consultation (natif)',
          description: consultation
            ? `reçu ${consultation.recu?.status ?? '—'} · état ${consultation.etat?.status ?? '—'}`
            : 'aucune',
          children: consultation
            ? [
                { kind: 'item' as const, label: 'request_id', description: consultation.requete },
                { kind: 'item' as const, label: 'statut reçu', description: `${consultation.recu?.status ?? '—'} (${consultation.recu?.code ?? '—'})` },
                { kind: 'item' as const, label: 'état appel', description: consultation.etat?.status ?? '—' }
              ]
            : []
        }
      ]
    };
  }

  private detailsEnfants(id: string): MissionNode[] {
    const d = this.state.getDetailMission(id);
    if (!d) {
      return [{ kind: 'item', label: 'détail', description: 'non chargé — coord.missionDetail' }];
    }
    return [
      { kind: 'item', label: 'rôle', description: d.role },
      { kind: 'item', label: 'empreinte', description: d.empreinte },
      { kind: 'item', label: 'arrêt', description: d.arret ? 'actif' : 'non' },
      { kind: 'item', label: 'preuves', description: (d.preuves.length > 0 ? d.preuves.join(', ') : 'aucune') + (d.truncated ? ' (tronquées)' : '') }
    ];
  }
}
