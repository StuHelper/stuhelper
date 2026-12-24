import { asset } from '@kit.AssetStoreKit'
import { util } from '@kit.ArkTS'
import { BusinessError } from '@kit.BasicServicesKit'
import { FlutterEngine, MethodCall, MethodCallHandler, MethodChannel, MethodResult } from '@ohos/flutter_ohos'

// Register from EntryAbility.configureFlutterEngine, after plugin registration.
export class StuHelperVault implements MethodCallHandler {
  static register(engine: FlutterEngine): void {
    const channel = new MethodChannel(engine.getDartExecutor().getBinaryMessenger(), 'org.stuhelper.app/vault')
    channel.setMethodCallHandler(new StuHelperVault())
  }

  onMethodCall(call: MethodCall, result: MethodResult): void {
    this.handle(call, result).catch((err: BusinessError) => {
      if (err.code === asset.ErrorCode.NOT_FOUND && (call.method === 'read' || call.method === 'clear')) {
        result.success(null)
      } else {
        result.error('VAULT_UNAVAILABLE', 'Secure storage operation failed', null)
      }
    })
  }

  private async handle(call: MethodCall, result: MethodResult): Promise<void> {
    const encoder = new util.TextEncoder()
    const attributes: asset.AssetMap = new Map()
    attributes.set(asset.Tag.ALIAS, encoder.encodeInto('stuhelper.refresh'))
    switch (call.method) {
      case 'read': {
        attributes.set(asset.Tag.RETURN_TYPE, asset.ReturnType.ALL)
        const values = await asset.query(attributes)
        if (values.length === 0) {
          result.success(null)
          return
        }
        const bytes = values[0].get(asset.Tag.SECRET) as Uint8Array
        result.success(util.TextDecoder.create('utf-8').decodeWithStream(bytes))
        return
      }
      case 'write': {
        const refresh = call.argument('refresh') as string
        attributes.set(asset.Tag.SECRET, encoder.encodeInto(refresh))
        attributes.set(asset.Tag.ACCESSIBILITY, asset.Accessibility.DEVICE_FIRST_UNLOCKED)
        attributes.set(asset.Tag.SYNC_TYPE, asset.SyncType.NEVER)
        attributes.set(asset.Tag.CONFLICT_RESOLUTION, asset.ConflictResolution.OVERWRITE)
        await asset.add(attributes)
        result.success(null)
        return
      }
      case 'clear':
        await asset.remove(attributes)
        result.success(null)
        return
      default:
        result.notImplemented()
    }
  }
}
