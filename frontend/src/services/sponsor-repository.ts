import {accountSessionKey} from '../pages/services/account'
import {serverEffectiveAddress} from '../pages/services/server'
import {queryClient, refreshQueries, scopedQueries} from './query'
import {claimSponsorOrder, fetchMySponsorAcknowledgment, fetchSponsorAcknowledgments, fetchSponsorCatalog,
  updateMySponsorAcknowledgment, verifySponsor} from './sponsor'
import type {SponsorVerification} from '../types/sponsor'

const accountQueries = scopedQueries('sponsor-account', accountSessionKey)
const serverQueries = scopedQueries('sponsor-public', serverEffectiveAddress)

/** 公共档位按服务器隔离，权益与订单回执按已验证账号隔离。 */
export const sponsorRepository = {
  verification: accountQueries('verification', (_: true) => verifySponsor()),
  catalog: serverQueries('catalog', (_: true) => fetchSponsorCatalog()),
  acknowledgments: serverQueries('acknowledgments', ([page, pageSize]: readonly [number, number]) =>
    fetchSponsorAcknowledgments({page, pageSize})),
  myAcknowledgment: accountQueries('my-acknowledgment', (_: true) => fetchMySponsorAcknowledgment()),
  async updateAcknowledgment(payload: Parameters<typeof updateMySponsorAcknowledgment>[0]) {
    const key = sponsorRepository.myAcknowledgment.keyOf(true)
    const server = serverEffectiveAddress.value
    const result = await updateMySponsorAcknowledgment(payload)
    if (key[1] === accountSessionKey.value) {
      await queryClient.cancelQueries({queryKey: key, exact: true})
      if (key[1] === accountSessionKey.value) queryClient.setQueryData(key, result)
    }
    if (server === serverEffectiveAddress.value) void refreshQueries(sponsorRepository.acknowledgments.filter())
    return result
  },
  async claim(orderNumber: string): Promise<SponsorVerification> {
    const key = sponsorRepository.verification.keyOf(true)
    const result = await claimSponsorOrder(orderNumber)
    if (key[1] === accountSessionKey.value) {
      await queryClient.cancelQueries({queryKey: key, exact: true})
      if (key[1] === accountSessionKey.value) queryClient.setQueryData(key, result)
      if (key[1] === accountSessionKey.value) void refreshQueries(sponsorRepository.myAcknowledgment.filter())
    }
    return result
  },
}
