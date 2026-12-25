// GENERATED CODE - DO NOT MODIFY BY HAND

part of 'community_channel_spec.dart';

// **************************************************************************
// JsonSerializableGenerator
// **************************************************************************

CommunityChannelSpec _$CommunityChannelSpecFromJson(Map<String, dynamic> json) {
  $checkKeys(
    json,
    allowedKeys: const ['channel', 'label_key', 'linked_kinds', 'zone'],
    requiredKeys: const ['channel', 'label_key', 'zone'],
    disallowNullValues: const ['channel', 'label_key', 'zone'],
  );
  return CommunityChannelSpec(
    channel: json['channel'] as String,
    labelKey: json['label_key'] as String,
    linkedKinds: (json['linked_kinds'] as List<dynamic>?)
        ?.map((e) => e as String)
        .toList(),
    zone: json['zone'] as String,
  );
}

Map<String, dynamic> _$CommunityChannelSpecToJson(
  CommunityChannelSpec instance,
) => <String, dynamic>{
  'channel': instance.channel,
  'label_key': instance.labelKey,
  'linked_kinds': ?instance.linkedKinds,
  'zone': instance.zone,
};
