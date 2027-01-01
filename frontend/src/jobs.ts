// Work the assistant was asked to do later.
import { reactive } from 'vue'
import { api, ApiError, errorText } from './api/client'
import { intlLocale, t } from './i18n'

export interface Job { id: number; chat: number; task: string; next_run: string; daily: boolean; state: 'waiting' | 'working' | 'done' | 'stopped' | 'error'; error?: string; last_run?: string }
export interface JobOffer { task: string; run_at: string; daily: boolean }
export interface JobNote { run_at: string; daily?: boolean }

export const zone = () => Intl.DateTimeFormat().resolvedOptions().timeZone

export const active = (j: Job) => j.state === 'waiting' || j.state === 'working'

export function useJobs() {
  const jobs = reactive({
    list: [] as Job[],
    async load() {
      try {
        jobs.list = (await api.get<{ jobs?: Job[] }>('/portal/ai/jobs')).jobs ?? []
      } catch {
        // Without the list the assistant still answers.
      }
    },
    async add(job: JobOffer & { chat: number }) {
      return api.post<{ job: Job; chat: number; title: string }>('/portal/ai/jobs', { ...job, zone: zone() })
    },
    async stop(id: number) {
      await api.post(`/portal/ai/jobs/${id}/stop`)
      await jobs.load()
    },
    async remove(id: number) {
      await api.delete(`/portal/ai/jobs/${id}`)
      await jobs.load()
    },
  })
  return jobs
}

const codes = ['too_many', 'past', 'too_small', 'not_ready', 'no_access', 'timeout', 'model', 'interrupted']
// Why a job was not taken, or a run failed, in words.
export const jobProblem = (code: string) => t(`jobs.problem.${codes.includes(code) ? code : 'other'}`)
export const jobError = (e: unknown) => jobProblem(e instanceof ApiError ? errorText(e, '') : '')

export function jobTime(iso: string): string {
  return new Intl.DateTimeFormat(intlLocale(), { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' }).format(new Date(iso))
}
