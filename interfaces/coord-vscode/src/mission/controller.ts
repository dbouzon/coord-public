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
      code: result.code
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
    const a0 = this.fabriqueA0();
    const detail = await a0.detailMission(missionId);
    this.state.setActiveMission(detail.mission_id);
    this.state.setDetailMission({
      id: detail.mission_id,
      status: detail.status,
      type: detail.type_mission,
      role: detail.role,
      empreinte: detail.empreinte,
      arret: detail.arret,
      preuves: (detail.preuves ?? []).map((p) => p.type),
      truncated: detail.truncated
    });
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
        this.state.setConsultation({ requete: result.requete, recu: result.recu, etat: result.etat });
        this.state.setDernierAppel({
          requestId: result.requete,
          operation: 'coord.lang.call.state.v1',
          statut: result.etat?.status ?? result.recu?.status ?? '—',
          code: result.recu?.code
        });
      }
    } catch (err) {
      this.state.setServerStatus({ reachable: false });
      this.emit('changed');
      throw err;
    }
    try {
      const a0 = this.fabriqueA0();
      const { items, tronquee } = await a0.missionsAvecTroncature();
      this.state.setHistoryIncomplete(tronquee);
      this.state.setMissions(items.map((m) => ({
        id: m.mission_id,
        title: m.type_mission || m.mission_id,
        status: m.status
      })));
      for (const m of items.slice(0, DETAILS_MAX)) {
        const d = await a0.detailMission(m.mission_id);
        const details: MissionDetails = {
          id: d.mission_id,
          status: d.status,
          type: d.type_mission,
          role: d.role,
          empreinte: d.empreinte,
          arret: d.arret,
          preuves: (d.preuves ?? []).map((p) => p.type),
          truncated: d.truncated
        };
        this.state.setDetailMission(details);
      }
    } catch {
      this.state.setMissions([]);
      this.state.setHistoryIncomplete(true);
    }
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
          description: this.state.getHistoryIncomplete() ? 'historique incomplet' : undefined,
          children: this.state.getMissions().map((m) => ({
            kind: 'mission' as const,
            label: m.title,
            description: `${m.id} · ${m.status}`,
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
          label: 'Dernier appel (natif)',
          description: appel ? `${appel.operation} · ${appel.statut}${appel.code ? ` (${appel.code})` : ''}` : 'aucun',
          children: appel
            ? [{ kind: 'item' as const, label: 'request_id', description: appel.requestId }]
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
      return [];
    }
    return [
      { kind: 'item', label: 'rôle', description: d.role },
      { kind: 'item', label: 'empreinte', description: d.empreinte },
      { kind: 'item', label: 'arrêt', description: d.arret ? 'actif' : 'non' },
      { kind: 'item', label: 'preuves', description: d.preuves.length > 0 ? d.preuves.join(', ') : 'aucune' + (d.truncated ? ' (tronquées)' : '') }
    ];
  }
}
