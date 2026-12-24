import type { Carte, ChargeEtatAppel, DernierAppel, MissionDetails, MissionSummary, RecuAdmission, ServerStatus } from '../protocol/types';

export interface DerniereConsultation {
  requete: string;
  recu?: RecuAdmission;
  etat?: ChargeEtatAppel;
}

export class MissionState {
  private serverStatus: ServerStatus = { reachable: false };
  private carte: Carte | null = null;
  private consultation: DerniereConsultation | null = null;
  private missions: MissionSummary[] = [];
  private detailsMissions = new Map<string, MissionDetails>();
  private activeMissionId: string | null = null;
  private dernierAppel: DernierAppel | null = null;
  private historyIncomplete = false;

  setServerStatus(status: ServerStatus): void {
    this.serverStatus = status;
  }

  getServerStatus(): ServerStatus {
    return this.serverStatus;
  }

  setCarte(carte: Carte): void {
    this.carte = carte;
  }

  getCarte(): Carte | null {
    return this.carte;
  }

  setConsultation(consultation: DerniereConsultation): void {
    this.consultation = consultation;
  }

  getConsultation(): DerniereConsultation | null {
    return this.consultation;
  }

  setMissions(missions: MissionSummary[]): void {
    this.missions = missions;
  }

  getMissions(): MissionSummary[] {
    return this.missions;
  }

  setDetailMission(details: MissionDetails): void {
    this.detailsMissions.set(details.id, details);
  }

  getDetailMission(id: string): MissionDetails | undefined {
    return this.detailsMissions.get(id);
  }

  setActiveMission(id: string | null): void {
    this.activeMissionId = id;
  }

  getActiveMission(): string | null {
    return this.activeMissionId;
  }

  setDernierAppel(appel: DernierAppel | null): void {
    this.dernierAppel = appel;
  }

  getDernierAppel(): DernierAppel | null {
    return this.dernierAppel;
  }

  setHistoryIncomplete(v: boolean): void {
    this.historyIncomplete = v;
  }

  getHistoryIncomplete(): boolean {
    return this.historyIncomplete;
  }
}
