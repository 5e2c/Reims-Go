import { coreEn, coreZh } from './domains/core.gen'
import { vmEn, vmZh } from './domains/vm.gen'

export const builtinDict: Record<'zh-CN' | 'en-US', Record<string, string>> = {
  'zh-CN': { ...coreZh, ...vmZh },
  'en-US': { ...coreEn, ...vmEn },
}

export function registerBuiltinDomain(zh: Record<string, string>, en: Record<string, string>): void {
  Object.assign(builtinDict['zh-CN'], zh)
  Object.assign(builtinDict['en-US'], en)
}
