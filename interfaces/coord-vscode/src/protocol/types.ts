export interface ServerStatus {
  reachable: boolean;
  version?: string;
  activeMissionId?: string;
}

export interface MissionSummary {
  id: string;
  title: string;
  status: string;
  updatedAt?: string;
}

export interface MissionDetails {
  id: string;
  status: string;
  type: string;
  role: string;
  empreinte: string;
  arret: boolean;
  preuves: string[];
  truncated: boolean;
}

export interface OpenMissionRequest {
  title: string;
  objective: string;
  project: string;
  version: string;
  participants: string[];
}

export type MissionOperationStatus = 'SUCCEEDED' | 'FAILED' | 'REJECTED' | 'UNKNOWN';

export interface MissionOperationResult {
  ok: boolean;
  status: MissionOperationStatus;
  missionId?: string;
  requestId?: string;
  code?: string;
  indetermine?: boolean;
  error?: string;
}

export interface CarteConnecteur {
  nom: string;
  adresse: string;
  type: string;
  octet: number;
  port: number;
}

export interface Carte {
  version: string;
  machine: string;
  revision: number;
  connecteurs: CarteConnecteur[];
}

export const TYPE_ADMISSION_V1 = 'coord.lang.admission.v1';
export const TYPE_CALL_V1 = 'coord.lang.call.v1';
export const TYPE_CALL_RESULT_V1 = 'coord.lang.call.result.v1';
export const TYPE_CALL_ERROR_V1 = 'coord.lang.call.error.v1';
export const TYPE_CALL_STATE_V1 = 'coord.lang.call.state.v1';
export const STATUT_ACCEPTE = 'ACCEPTED' as const;
export const STATUT_REJETE = 'REJECTED' as const;
export const STATUT_REUSSI = 'SUCCEEDED' as const;
export const STATUT_ECHOUE = 'FAILED' as const;
export const STATUT_INCONNU = 'UNKNOWN' as const;
export const CODE_CONFLIT_APPEL = 'REQUEST_CONFLICT';
export const OPERATION_MISSION_OPEN = 'mission.open';
export const ADRESSE_TOUR = 'coordinatrice@systeme';

export interface RecuAdmission {
  type: string;
  packet_id: string;
  packet_fingerprint: string;
  status: string;
  code: string;
}

export interface ChargeEtatAppel {
  type: string;
  request_id: string;
  status: string;
}

export interface ChargeAppel {
  type: string;
  request_id: string;
  operation: string;
  params: unknown;
  deadline_at: string;
}

export interface ChargeResultatAppel {
  type: string;
  request_id: string;
  status: string;
  result?: unknown;
}

export interface ChargeErreurAppel {
  type: string;
  request_id: string;
  code: string;
}

export interface ConsultationResult {
  ok: boolean;
  requete?: string;
  carte?: Carte;
  recu?: RecuAdmission;
  etat?: ChargeEtatAppel;
  error?: string;
}

export interface DernierAppel {
  requestId: string;
  operation: string;
  statut: string;
  code?: string;
  params?: unknown;
}

export type MissionNodeKind = 'server' | 'mission' | 'section' | 'item';

export interface MissionNode {
  kind: MissionNodeKind;
  label: string;
  description?: string;
  id?: string;
  children?: MissionNode[];
}
