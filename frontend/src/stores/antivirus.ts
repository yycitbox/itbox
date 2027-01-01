import { defineStore } from 'pinia'
import { api } from '../api/client'

export interface ScannerStatus { state: 'working' | 'starting' | 'down'; engine: string; definitions: string }
export interface QuarantinedFile { id: number; threat: string; source: string; path: string; user: string; size: number; at: string }
export interface AntivirusEvent { at: string; kind: string; path: string; user: string; threat: string; detail: string }

export const useAntivirusStore = defineStore('antivirus', {
  state: () => ({
    status: { state: 'starting', engine: '', definitions: '' } as ScannerStatus,
    items: [] as QuarantinedFile[],
    events: [] as AntivirusEvent[],
  }),
  actions: {
    async fetchAll() {
      const [status, quarantine, log] = await Promise.all([
        api.get<ScannerStatus>('/antivirus/status'),
        api.get<{ items: QuarantinedFile[] }>('/antivirus/quarantine'),
        api.get<{ events: AntivirusEvent[] }>('/antivirus/events'),
      ])
      this.status = status
      this.items = quarantine.items ?? []
      this.events = log.events ?? []
    },
    restore(id: number) {
      return api.post<{ path: string }>(`/antivirus/quarantine/${id}/restore`, {})
    },
    remove(id: number) {
      return api.delete(`/antivirus/quarantine/${id}`)
    },
  },
})
